package com.markio520.cloudymusic.playback

import com.markio520.cloudymusic.core.ResolvedStream
import com.markio520.cloudymusic.model.TrackItem
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.async
import kotlinx.coroutines.cancelAndJoin
import kotlinx.coroutines.test.runTest
import kotlinx.coroutines.yield
import org.junit.Assert.assertArrayEquals
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class QueueStreamsTest {
    private val track = TrackItem("src:1:a:42", "歌曲", "歌手", sourceId = "a", rawSourceJson = "{}")

    private fun stream(url: String) = ResolvedStream(url, "FLAC", 0, 0, "test", false)

    @Test
    fun concurrentLoaderAndTransitionShareOneRequestAndRefreshAfterExpiry() = runTest {
        var requests = 0
        val pending = CompletableDeferred<Unit>()
        val streams = QueueStreams(this) {
            requests++
            pending.await()
            stream("https://example.invalid/$requests")
        }
        val preload = async { streams.get(track) }
        val transition = async { streams.get(track) }
        yield()
        pending.complete(Unit)
        assertEquals(preload.await(), transition.await())
        assertEquals("https://example.invalid/1", streams.get(track)?.url)
        assertEquals(1, requests)
        streams.invalidate(track.identityKey)
        assertEquals("https://example.invalid/2", streams.get(track)?.url)
        assertEquals(2, requests)
        streams.clear()
        assertEquals("https://example.invalid/3", streams.get(track)?.url)
    }

    @Test
    fun cancelledSelectionDoesNotCancelPrebufferOrPublishIntoAnotherTrack() = runTest {
        val pending = CompletableDeferred<Unit>()
        val second = track.copy(identityKey = "src:1:b:42", sourceId = "b")
        val streams = QueueStreams(this) {
            if (it == track) pending.await()
            stream(it.identityKey)
        }
        var displayed: String? = null
        val stale = async { displayed = streams.get(track)?.url }
        yield()
        stale.cancelAndJoin()
        displayed = streams.get(second)?.url
        pending.complete(Unit)
        assertEquals(track.identityKey, streams.get(track)?.url)
        assertEquals(second.identityKey, displayed)
    }

    @Test
    fun localPlaybackNeverResolvesAndEmptyUrlsFailCleanly() = runTest {
        var requests = 0
        val streams = QueueStreams(this) {
            requests++
            stream(" ")
        }
        assertNull(streams.get(TrackItem("local", "歌曲", "歌手", uri = "content://test/file")))
        assertEquals(0, requests)
        assertNull(streams.get(track))
        assertEquals(1, requests)
        assertNull(streams.get(track))
        assertEquals(2, requests)
    }

    @Test
    fun downloadedSongPlaysItsFileAndGoesOnlineWhenTheFileFails() = runTest {
        var file: String? = "content://media/7"
        var online = 0
        val streams = QueueStreams(this, downloaded = { file }) {
            online++
            stream("https://example.invalid/$online")
        }
        assertEquals("content://media/7", streams.get(track)?.url)
        assertEquals(0, online)

        // A damaged file is still there, so it must not be picked again.
        assertTrue(streams.skipLocalFile(track.identityKey))
        assertEquals("https://example.invalid/1", streams.get(track)?.url)
        assertFalse(streams.skipLocalFile(track.identityKey))
        streams.invalidate(track.identityKey)
        assertEquals("https://example.invalid/2", streams.get(track)?.url)

        // Downloaded again to another place, then deleted outside the app.
        file = "content://media/8"
        streams.invalidate(track.identityKey)
        assertEquals("content://media/8", streams.get(track)?.url)
        file = null
        streams.invalidate(track.identityKey)
        assertEquals("https://example.invalid/3", streams.get(track)?.url)
        assertFalse(streams.skipLocalFile(track.identityKey))
    }

    @Test
    fun queueIdentityPreservesOrderAndRepeatedEntries() {
        val second = track.copy(identityKey = "src:1:b:42", sourceId = "b")
        val queue = listOf(track, second, track)
        assertTrue(queue.sameQueue(listOf(track.copy(lyricsText = "歌词"), second, track)))
        assertFalse(queue.sameQueue(listOf(track, track, second)))
        assertFalse(queue.sameQueue(listOf(track, second)))
    }

    @Test
    fun playingNextInShuffleKeepsTheRemainingOrder() {
        // Old order 2, 0, 3, 1, currently playing 0. Inserting 1 shifts old 1..3.
        val order = intArrayOf(2, 0, 3, 1)
        assertArrayEquals(intArrayOf(3, 0, 1, 4, 2), insertNext(order, 1))
        assertArrayEquals(intArrayOf(2, 0, 3, 4, 1), insertNext(order, 4))
    }

    @Test
    fun shuffleRestartPreservesRepeatedTracksAndRelativePlayNextOrder() {
        val keys = listOf("track:一", "track:二", "track:一", "track:四")
        val order = intArrayOf(2, 0, 3, 1)
        val restored = SavedShuffle.decode(keys, SavedShuffle.encode(keys, order))!!
        assertArrayEquals(order, restored)
        assertArrayEquals(intArrayOf(3, 0, 1, 4, 2), insertNext(restored, 1))
    }

    @Test
    fun shuffleRestartRejectsChangedQueuesAndMalformedPermutations() {
        val ids = listOf("a", "b", "c")
        val snapshot = SavedShuffle.encode(ids, intArrayOf(1, 2, 0))
        assertNull(SavedShuffle.decode(ids.reversed(), snapshot))
        assertNull(SavedShuffle.decode(ids.drop(1), snapshot))
        assertNull(SavedShuffle.decode(ids, ""))
        for (invalid in listOf("1,2", "0,0,2", "3,0,1", "-1,0,1", "a,0,1")) {
            assertNull(SavedShuffle.decode(ids, snapshot.substringBefore(':') + ":" + invalid))
        }
        assertNull(SavedShuffle.decode(emptyList(), ""))
        assertEquals("", SavedShuffle.encode(emptyList(), intArrayOf()))
    }

    @Test
    fun aSourceWhoseAddressDidNotPlayIsLeftOutOfTheNextRequest() = runTest {
        var skipped = emptySet<String>()
        lateinit var streams: QueueStreams
        streams = QueueStreams(this) {
            skipped = streams.skippedSources(it.identityKey)
            listOf("a", "b").firstOrNull { id -> id !in skipped }?.let { id -> stream("https://example.invalid/$id").copy(sourceId = id) }
        }
        assertFalse("nothing was asked yet", streams.skipSource(track.identityKey))
        assertEquals("a", streams.get(track)?.sourceId)
        assertTrue(streams.skipSource(track.identityKey))
        assertEquals("b", streams.get(track)?.sourceId)
        assertTrue(streams.skipSource(track.identityKey))
        assertNull(streams.get(track))
        assertEquals(setOf("a", "b"), skipped)
        assertFalse(streams.skipSource(track.identityKey))
        streams.forgetSkippedSources(track.identityKey)
        assertEquals("a", streams.get(track)?.sourceId)
    }
}
