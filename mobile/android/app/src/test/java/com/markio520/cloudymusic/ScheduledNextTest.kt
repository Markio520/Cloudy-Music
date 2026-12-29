package com.markio520.cloudymusic

import androidx.media3.common.util.UnstableApi
import androidx.media3.exoplayer.source.ShuffleOrder
import com.markio520.cloudymusic.model.TrackItem
import com.markio520.cloudymusic.playback.QueueShuffleOrder
import com.markio520.cloudymusic.playback.initialShuffleOrder
import com.markio520.cloudymusic.playback.insertAllNext
import com.markio520.cloudymusic.playback.remainingAfter
import kotlin.random.Random
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

@androidx.annotation.OptIn(UnstableApi::class)
class ScheduledNextTest {
    private fun songs(names: String) = names.map {
        TrackItem(identityKey = it.toString(), title = it.toString(), artist = "歌手", uri = "content://test/$it", addedAt = 1L)
    }

    @Test
    fun successiveRequestsReserveRowsEvenWhenAlreadyNextOrMovedFromBeforeCurrent() {
        val first = songs("BXAZ").insertAllNext(1, songs("A"))
        assertEquals(songs("BXAZ"), first.queue)
        val second = first.queue.insertAllNext(first.currentIndex, songs("B"), first.insertionIndex)
        assertEquals(songs("XABZ"), second.queue)
        assertEquals(0, second.currentIndex)
        assertEquals(listOf(0), second.removedIndices)
        val third = second.queue.insertAllNext(second.currentIndex, songs("C"), second.insertionIndex)
        assertEquals(songs("XABCZ"), third.queue)
        assertEquals(3, third.insertionIndex)
        val batch = third.queue.insertAllNext(0, songs("XBDADE"), third.insertionIndex)
        assertEquals(songs("XABCDEZ"), batch.queue)
        assertEquals(songs("DE"), batch.inserted)
        val duplicate = songs("AXA").insertAllNext(1, songs("A"))
        assertEquals(songs("AXA"), duplicate.queue)
        assertEquals(1, duplicate.currentIndex)
    }

    @Test
    fun advancingKeepsOnlyUnplayedRequestsAndLeavingTheBlockResetsIt() {
        val active = (1..4).remainingAfter(2)
        assertEquals(2..4, active)
        assertTrue(active.remainingAfter(1).isEmpty())
        assertTrue(active.remainingAfter(4).isEmpty())
        assertTrue(active.remainingAfter(6).remainingAfter(2).isEmpty())
        val next = songs("ZXABCY").insertAllNext(2, songs("D"), active.last)
        assertEquals(songs("ZXABCDY"), next.queue)
    }

    @Test
    fun aNewShuffleStartsWithCurrentAndScheduledRowsThenPermutesTheRemainder() {
        assertEquals(listOf(0), initialShuffleOrder(1, 0).toList())
        val rounds = (0..12).map { initialShuffleOrder(8, 3, 5, Random(it)).toList() }
        rounds.forEach {
            assertEquals(listOf(3, 4, 5), it.take(3))
            assertEquals((0..7).toList(), it.sorted())
        }
        assertTrue(rounds.distinct().size > 1)
        for (current in 0..7) assertEquals(current, initialShuffleOrder(8, current).first())
    }

    @Test
    fun media3KeepsFifoAtQueueEndAndInAnInitiallyEmptyShuffle() {
        fun ShuffleOrder.rows() = generateSequence(firstIndex) { getNextIndex(it).takeIf { i -> i >= 0 } }.toList()
        fun order(vararg items: Int) =
            QueueShuffleOrder(ShuffleOrder.DefaultShuffleOrder(items, 17L)) { _, _ -> true }
        val afterA = order(1, 2, 0).cloneAndInsert(3, 1)
        val afterBC = afterA.cloneAndInsert(4, 2)
        assertEquals(listOf(1, 2, 3, 4, 5, 0), afterBC.rows())
        assertEquals(listOf(0, 1, 2), order().cloneAndInsert(0, 3).rows())
    }
}
