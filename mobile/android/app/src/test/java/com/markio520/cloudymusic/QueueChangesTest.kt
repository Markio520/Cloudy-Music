package com.markio520.cloudymusic.playback

import com.markio520.cloudymusic.model.PlayMode
import com.markio520.cloudymusic.model.TrackItem
import com.markio520.cloudymusic.ui.player.QueueBack
import com.markio520.cloudymusic.ui.player.QueueMode
import com.markio520.cloudymusic.ui.player.queueBack
import com.markio520.cloudymusic.ui.player.queueSummary
import kotlinx.coroutines.test.runTest
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class QueueChangesTest {
    private fun local(id: String) = TrackItem(id, id, "歌手", uri = "content://media/$id")
    private fun online(id: String, uri: String = "") = TrackItem(id, id, "歌手", uri = uri, sourceId = "a", rawSourceJson = "{}")
    private fun keys(queue: List<TrackItem>) = queue.map { it.identityKey }

    @Test
    fun undoReturnsToTheRemovedSongButNeverInterruptsAnother() {
        val queue = listOf("a", "b", "c").map(::local)
        // 移走的正是当前歌：撤销回到它原来的位置。
        assertNull(undoKeepIndex(QueueUndoSnapshot(queue, 1, 42_000L, currentLost = true), "c"))
        // 移走的是别的歌：现在放的接着放，哪怕期间已经切到下一首。
        val kept = QueueUndoSnapshot(queue, 1, 42_000L, currentLost = false)
        assertEquals(1, undoKeepIndex(kept, "b"))
        assertEquals(2, undoKeepIndex(kept, "c"))
        assertNull(undoKeepIndex(kept, "x"))
        assertNull(undoKeepIndex(kept, null))
    }

    @Test
    fun aRepeatedSongLosesOnlyTheChosenRow() {
        val queue = listOf("a", "b", "a", "c").map(::local)
        val result = removeRowsAt(queue, 3, setOf(2))
        assertEquals(listOf("a", "b", "c"), keys(result.queue))
        assertEquals(2, result.currentIndex)
        assertEquals(1, removeRowsAt(queue, 2, setOf(2, 3)).currentIndex)
    }

    @Test
    fun removalsBecomeFewPlayerCommands() {
        assertEquals(listOf(0 to 2, 5 to 5, 7 to 8), contiguousRuns(listOf(0, 1, 2, 5, 7, 8)))
        assertEquals(1, contiguousRuns((0 until 3_000).toList()).size)
        assertTrue(contiguousRuns(emptyList()).isEmpty())
    }

    @Test
    fun deletedFilesGoOnlineWhereTheyCan() {
        val queue = listOf(local("local:dl:1"), local("x"), online("src:2", uri = "file:///2.flac"), local("local:dl:3"), online("src:3"))
        val swaps = onlineReplacements(
            queue,
            setOf("local:dl:1", "x", "src:2", "local:dl:3"),
            mapOf("local:dl:1" to online("src:1", uri = "file:///1.flac"), "local:dl:3" to online("src:3")),
        )
        assertEquals("src:1", swaps[0]?.identityKey)
        assertEquals("", swaps[0]?.uri)
        assertNull("没有在线来源", swaps[1])
        assertEquals("src:2", swaps[2]?.identityKey)
        assertEquals("", swaps[2]?.uri)
        assertNull("在线版本已在队列里，不重复", swaps[3])
        assertEquals(2, swaps.size)
    }

    @Test
    fun aDeletedDownloadIsNotTriedAgain() = runTest {
        var file: String? = "content://media/7"
        val song = online("src:7")
        val streams = QueueStreams(this, downloaded = { file }) {
            com.markio520.cloudymusic.core.ResolvedStream("https://example.invalid/7", "FLAC", 0, 0, "test", false)
        }
        assertEquals("content://media/7", streams.get(song)?.url)
        assertEquals("content://media/7", streams.localFileOf("src:7"))
        file = null
        streams.forgetLocalFile("src:7")
        assertEquals("https://example.invalid/7", streams.get(song)?.url)
        assertNull(streams.localFileOf("src:7"))
    }

    @Test
    fun songsWithAnOnlineSourceAreCheckedWhenTheyPlayNotWhenQueued() {
        assertTrue(online("a", uri = "file:///sd/a.flac").playsThroughResolver())
        assertTrue(online("a", uri = "content://media/1").playsThroughResolver())
        assertFalse(local("a").playsThroughResolver())
        assertEquals("content://media/1", online("a", uri = "content://media/1").localFileUri())
        assertNull(online("a", uri = "https://example.invalid/a").localFileUri())
    }

    @Test
    fun backLeavesTheModeBeforeClosingTheSheet() {
        assertEquals(QueueBack.TO_LIST, queueBack(QueueMode.BATCH, searching = false))
        assertEquals(QueueBack.TO_LIST, queueBack(QueueMode.REORDER, searching = false))
        assertEquals(QueueBack.TO_LIST, queueBack(QueueMode.LIST, searching = true))
        assertEquals(QueueBack.CLOSE, queueBack(QueueMode.LIST, searching = false))
    }

    @Test
    fun clearPlayedUsesShuffleOrderNotQueueOrderWhileShuffling() {
        // Queue order 0..5, but true playback order is 3,0,4,1,5,2; currently on queue index 4 (3rd
        // played). Only 3 and 0 have actually played — 1,5,2 are still to come despite sitting before
        // index 4 in the plain queue order, so the old "0 until currentIndex" rule would wrongly
        // clear song 1 too and miss nothing already played after it.
        val order = listOf(3, 0, 4, 1, 5, 2)
        assertEquals(listOf(3, 0), playedRows(6, 4, PlayMode.SHUFFLE, order))
        // Already on the first song of the shuffle order: nothing played yet.
        assertEquals(emptyList<Int>(), playedRows(6, 3, PlayMode.SHUFFLE, order))
        // Sequential play still clears everything before currentIndex in queue order.
        assertEquals(listOf(0, 1, 2, 3), playedRows(6, 4, PlayMode.SEQUENTIAL, order))
        // Shuffle order hasn't been recomputed for this queue size yet: fall back to original order.
        assertEquals(listOf(0, 1, 2, 3), playedRows(6, 4, PlayMode.SHUFFLE, listOf(1, 0)))
        assertEquals(emptyList<Int>(), playedRows(6, 0, PlayMode.SHUFFLE, order))
    }

    @Test
    fun theHeaderShowsHowLongTheQueueIs() {
        assertEquals("32 首 · 2 小时 5 分", queueSummary(32, 125 * 60_000L))
        assertEquals("3 首 · 11 分钟", queueSummary(3, 11 * 60_000L + 5_000L))
        assertEquals("1 首 · 1 小时", queueSummary(1, 3_600_000L))
        assertEquals("2 首", queueSummary(2, 0L))
    }
}
