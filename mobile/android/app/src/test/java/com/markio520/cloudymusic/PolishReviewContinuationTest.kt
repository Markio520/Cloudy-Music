package com.markio520.cloudymusic

import com.markio520.cloudymusic.core.CloudProgressExtra
import com.markio520.cloudymusic.core.CloudSong
import com.markio520.cloudymusic.data.cloud.CloudSyncCoordinator
import com.markio520.cloudymusic.data.cloud.localQueue
import com.markio520.cloudymusic.model.TrackItem
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class PolishReviewContinuationTest {
    @Test
    fun matchingMetadataCannotReplaceAnExplicitOnlineIdentity() {
        val song = CloudSong("demo", "a", "同名", "歌手", "专辑", 61000L)
        val progress = CloudProgressExtra(song, 0L, 100L)
        val exact = TrackItem(
            "src:4:demo:a", song.title, song.artist, song.album, song.duration,
            sourceId = "demo", sourceKey = "a", rawSourceJson = "{}",
        )
        for (other in listOf(
            exact.copy(identityKey = "src:4:demo:b", sourceKey = "b"),
            exact.copy(identityKey = "src:4:else:a", sourceId = "else"),
        )) {
            val missing = CloudSyncCoordinator.resolveRemoteContinuation(progress, null, listOf(other))!!
            assertTrue(missing.needsRematch)
            assertFalse(missing.autoStartPlayback)
            assertNull(missing.localQueue(listOf(other)))
            val found = CloudSyncCoordinator.resolveRemoteContinuation(progress, null, listOf(other, exact))!!
            assertEquals(0L, found.positionMs)
            assertEquals(listOf(exact), found.localQueue(listOf(other, exact))?.tracks)
            assertNull(found.localQueue(listOf(other)))
        }
    }
}
