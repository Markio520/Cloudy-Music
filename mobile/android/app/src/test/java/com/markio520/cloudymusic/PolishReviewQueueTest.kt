package com.markio520.cloudymusic.playback

import com.markio520.cloudymusic.core.ResolvedStream
import com.markio520.cloudymusic.model.TrackItem
import kotlinx.coroutines.test.runTest
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class PolishReviewQueueTest {
    private val queue = listOf("a", "b", "a", "c").map {
        TrackItem(it, "同名", "歌手", uri = "content://fixture/$it")
    }

    @Test
    fun downloadSupersedesPrefetchedStreamAndAnOlderBrokenCopy() = runTest {
        val a = queue.first().copy(sourceId = "demo", sourceKey = "a", rawSourceJson = "{}", uri = "")
        val b = a.copy(identityKey = "b", sourceKey = "b")
        var local: String? = null
        var requests = 0
        val streams = QueueStreams(this, downloaded = { if (it == a) local else null }) {
            requests++
            ResolvedStream("fixture:${it.identityKey}", "FLAC", 0, 0, "demo", false)
        }
        assertEquals("fixture:a", streams.get(a)?.url)
        assertEquals("fixture:b", streams.get(b)?.url)
        local = "content://fixture/saved"
        streams.fileDownloaded(a.identityKey)
        assertEquals(local, streams.get(a)?.url)
        assertEquals("fixture:b", streams.get(b)?.url)
        assertEquals(2, requests)

        assertTrue(streams.skipLocalFile(a.identityKey))
        assertEquals("fixture:a", streams.get(a)?.url)
        streams.fileDownloaded(a.identityKey)
        assertEquals(local, streams.get(a)?.url)
        assertEquals(3, requests)
    }

    @Test
    fun undoAfterSkippingToSecondCopyKeepsThatRow() {
        // Remove C while B is playing, then advance to the second A.
        val saved = QueueUndoSnapshot(queue, 1, 42000L, currentLost = false, removedIndices = listOf(3))
        assertEquals(2, undoKeepIndex(saved, "a", 2))
    }

    @Test
    fun undoMapsSurvivingCopyAcrossMultipleRemovedRows() {
        // Removing the first A and B while C plays leaves [A, C]. Switching to A
        // before undo must keep the one that survived, at original index 2.
        val saved = QueueUndoSnapshot(queue, 3, 42000L, currentLost = false, removedIndices = listOf(0, 1))
        assertEquals(2, undoKeepIndex(saved, "a", 0))
        assertEquals(3, undoKeepIndex(saved, "c", 1))
        assertNull(undoKeepIndex(saved.copy(currentIndex = 0, currentLost = true), "a", 0))
    }
}
