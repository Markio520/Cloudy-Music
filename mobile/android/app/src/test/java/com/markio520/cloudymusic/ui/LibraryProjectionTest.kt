package com.markio520.cloudymusic.ui

import com.markio520.cloudymusic.data.local.CategorySortFilterPrefs
import com.markio520.cloudymusic.data.discovery.DiscoveryContext
import com.markio520.cloudymusic.data.discovery.SmartDiscoveryEngine
import com.markio520.cloudymusic.model.albumsMatching
import com.markio520.cloudymusic.data.local.LibrarySortField
import com.markio520.cloudymusic.data.local.MediaStoreExtraMetadata
import com.markio520.cloudymusic.model.BatchSelectionState
import com.markio520.cloudymusic.model.TrackItem
import com.markio520.cloudymusic.ui.screens.LibraryRequest
import com.markio520.cloudymusic.ui.screens.insightTracks
import com.markio520.cloudymusic.ui.screens.SnapshotRef
import com.markio520.cloudymusic.ui.screens.playlistRows
import com.markio520.cloudymusic.ui.screens.previewCovers
import com.markio520.cloudymusic.ui.screens.recentRows
import com.markio520.cloudymusic.ui.screens.songsToAdd
import com.markio520.cloudymusic.ui.screens.uniqueRows
import kotlinx.coroutines.CoroutineStart
import kotlinx.coroutines.Job
import kotlinx.coroutines.launch
import kotlinx.coroutines.runBlocking
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNotSame
import org.junit.Assert.assertSame
import org.junit.Assert.assertTrue
import org.junit.Test

class LibraryProjectionTest {
    private val tracks = List(10_000) { i ->
        TrackItem(
            "local:$i", "Song ${i % 100}", "Artist ${i % 5}", "Album ${i % 50}",
            uri = "file:///synthetic/$i/same.flac", coverUri = "content://synthetic/$i",
            addedAt = i.toLong(), format = if (i % 2 == 0) "FLAC" else "MP3",
        )
    }

    private fun request(input: List<TrackItem> = tracks) = LibraryRequest(
        "songs", SnapshotRef(input), "", CategorySortFilterPrefs(LibrarySortField.ADDED_AT),
        SnapshotRef(emptyList()), SnapshotRef(MediaStoreExtraMetadata(emptyMap(), emptyMap(), emptyMap())),
        SnapshotRef(emptyMap()),
    )

    @Test
    fun cachedRowsRespectOrderQueryFormatAndReplacedFiles() = runBlocking {
        val input = request(tracks + tracks[3])
        val first = input.resolve(null)
        assertEquals(10_000, first.tracks.size)
        assertEquals("local:9999", first.tracks.first().identityKey)
        assertEquals(9_999, first.positions["local:0"])
        assertSame(first, input.copy().resolve(first))
        val next = input.copy(
            query = "artist 2",
            prefs = CategorySortFilterPrefs(LibrarySortField.ADDED_AT, ascending = true, formatFilter = "FLAC"),
        ).resolve(first)
        assertEquals(1_000, next.tracks.size)
        assertEquals("local:2", next.tracks.first().identityKey)
        val updated = tracks.toMutableList()
        updated[2] = tracks[2].copy(durationMs = 9000L, coverUri = "content://synthetic/replaced")
        val fresh = input.copy(tracks = SnapshotRef(updated)).resolve(first)
        assertNotSame(first, fresh)
        assertSame(updated[2], fresh.tracks[fresh.positions.getValue("local:2")])
        assertTrue(input.copy(tracks = SnapshotRef(emptyList())).resolve(first).positions.isEmpty())
        assertTrue(input.copy(query = "no match").resolve(first).tracks.isEmpty())
        assertNotSame(first, input.copy(extra = SnapshotRef(input.extra.value.copy(years = mapOf("local:2" to 2026)))).resolve(first))
    }

    @Test
    fun canceledBuildStopsDuringScanAndCannotPublish() = runBlocking {
        lateinit var job: Job
        var reads = 0
        val input = object : AbstractList<TrackItem>() {
            override val size = tracks.size
            override fun get(index: Int): TrackItem {
                if (++reads == 10) job.cancel()
                return tracks[index]
            }
        }
        var published = false
        job = launch(start = CoroutineStart.LAZY) {
            request(input).resolve(null)
            published = true
        }
        job.join()
        assertTrue(job.isCancelled && !published)
        assertTrue("reads=$reads", reads in 10..257)
        println("canceled after 10 source reads, stopped at $reads / ${tracks.size}")
    }

    @Test
    fun playlistOccurrencesSurviveReorderingAndSelectionUsesTheRightScope() {
        val duplicate = tracks[42]
        val full = playlistRows(tracks + duplicate, "")
        val reversed = playlistRows(tracks.asReversed() + duplicate, "")
        assertEquals(10_001, full.keys.toSet().size)
        assertEquals(full.keys[42], reversed.keys[9_957])
        assertEquals(full.keys.last(), reversed.keys.last())
        val picked = listOf("local:99", "local:42", "local:22")
        val selected = BatchSelectionState(true, picked.toSet())
        val filtered = playlistRows(tracks, " ARTIST 2 ").tracks
        val pruned = selected.pruneToVisible(filtered)
        assertEquals(1, pruned.prunedCount)
        assertEquals(listOf(tracks[22], tracks[42]), pruned.state.orderedSelected(filtered))
        // 添加歌曲单独保留跨关键词勾选，按勾选顺序添加，过滤歌单中已有歌曲。
        val index = tracks.associateBy { it.identityKey }
        assertEquals(listOf(tracks[99], tracks[42]), songsToAdd(index, picked, setOf("local:22")))
    }

    @Test
    fun recentGroupsAddressExactOccurrencesWithoutScanningRows() {
        val entries = tracks.mapIndexed { i, track -> track to (i / 250 * 86_400_000L) }
        val rows = recentRows(entries + entries.last(), "")
        assertEquals(10_001, rows.keys.toSet().size)
        rows.groups.forEachIndexed { day, group ->
            group.items.forEachIndexed { i, item ->
                assertSame(item.first, rows.tracks[rows.offsets[day] + i])
            }
        }
        assertEquals(2000, recentRows(entries, "artist 3").tracks.size)
        assertTrue(recentRows(emptyList(), "").groups.isEmpty())
        val oldComparisons = tracks.size.toLong() * (tracks.size + 1) / 2
        println("10k unique history rows, old indexOfFirst comparisons=$oldComparisons, new offset lookups=${tracks.size}")
    }

    @Test
    fun openingSecondEditionKeepsItsMembersAfterReorderingAndArtworkRefresh() {
        fun member(n: Int, albumId: Long) = tracks[n].copy(
            album = "Twin", artist = "Artist",
            coverUri = "content://media/external/audio/media/$n#cloudy-audio-cover:$albumId;v=1",
        )
        val songs = listOf(member(0, 41), member(1, 42), member(2, 41), member(3, 42))
        val summaries = songs.albumsMatching(songs)
        assertEquals(2, summaries.size)
        val page = MusicPage.Album(summaries[1])
        assertEquals(42L, page.mediaAlbumId)
        assertEquals(page, MusicPage.Album(songs[1]))
        fun open(input: List<TrackItem>) = SmartDiscoveryEngine.buildAlbumDetailByTitleAndArtist(
            page.name, page.artist, DiscoveryContext(input), page.mediaAlbumId,
        )
        val reordered = songs.reversed().map { it.copy(coverUri = it.coverUri.replace(";v=1", ";v=2")) }
        for (input in listOf(songs, reordered)) {
            val detail = requireNotNull(open(input))
            assertEquals(listOf("local:1", "local:3"), detail.allTracks.map { it.identityKey })
            assertEquals(page, MusicPage.Album(detail))
            assertEquals(41L, MusicPage.Album(detail.relatedAlbums.single()).mediaAlbumId)
            val hits = SmartDiscoveryEngine.searchEnhanced("Twin", DiscoveryContext(input)).albums
            assertEquals(setOf(41L, 42L), hits.map { MusicPage.Album(it.album).mediaAlbumId }.toSet())
        }
        org.junit.Assert.assertNull(open(listOf(songs[0], songs[2])))
    }

    @Test
    fun historyMetadataCannotReplaceTheCurrentLibraryEntry() {
        val older = tracks[0].copy(title = "Old")
        val extra = tracks[1].copy(identityKey = "remote", title = "Favorite")
        val index = insightTracks(MainUiState(
            localTracks = tracks,
            favoriteTracks = listOf(extra, older),
            recentTracks = listOf(older, extra.copy(title = "History")),
        ))
        assertEquals(10_001, index.size)
        assertSame(tracks[0], index[older.identityKey])
        assertSame(extra, index["remote"])
    }

    @Test
    fun coverAllocationSampleOnSupportedJvms() {
        // Host JDK telemetry is optional. The deterministic counts below run on every JVM.
        val factory = Class.forName("java.lang.management.ManagementFactory")
        val bean = factory.getMethod("getThreadMXBean").invoke(null)
        val telemetry = Class.forName("com.sun.management.ThreadMXBean")
        org.junit.Assume.assumeTrue("JVM thread allocations unavailable", telemetry.isInstance(bean) &&
            telemetry.getMethod("isThreadAllocatedMemorySupported").invoke(bean) == true &&
            telemetry.getMethod("isThreadAllocatedMemoryEnabled").invoke(bean) == true)
        val bytes = telemetry.getMethod("getThreadAllocatedBytes", Long::class.javaPrimitiveType)
        val thread = Thread.currentThread().id
        val expected = tracks.take(4).map { it.coverUri }
        fun measured(build: () -> List<String>): Long {
            repeat(3) { assertEquals(expected, build()) }
            val before = (bytes.invoke(bean, thread) as Long)
            repeat(10) { assertEquals(expected, build()) }
            return (bytes.invoke(bean, thread) as Long) - before
        }
        val old = measured { tracks.map { it.coverUri }.filter { it.isNotBlank() }.distinct().take(4) }
        val next = measured { tracks.previewCovers() }
        println("host JVM allocated bytes, 10 x 10000 covers, eager=$old, bounded=$next")
        assertTrue("eager=$old, bounded=$next", old > next)
    }

    @Test
    fun projectionsBoundCoverReadsReuseUniqueInputAndSkipWorkOnCacheHits() = runBlocking {
        var reads = 0
        val input = object : AbstractList<TrackItem>() {
            override val size = tracks.size
            override fun get(index: Int) = tracks[index].also { reads++ }
        }
        val old = input.map { it.coverUri }.filter { it.isNotBlank() }.distinct().take(4)
        assertEquals(10_000, reads)
        reads = 0
        assertEquals(old, input.previewCovers())
        assertEquals(4, reads)
        assertSame(input, input.uniqueRows { it.identityKey })
        val request = request(input)
        val first = request.resolve(null)
        reads = 0
        repeat(10) { assertSame(first, request.resolve(first)) }
        assertEquals(0, reads)
        val oldGrid = tracks.chunked(2)
        assertEquals(5000, oldGrid.size)
        println("cover reads=10000->4, unchanged tab returns=10, source reads=$reads, previous eager album pairs=${oldGrid.size}")
    }
}
