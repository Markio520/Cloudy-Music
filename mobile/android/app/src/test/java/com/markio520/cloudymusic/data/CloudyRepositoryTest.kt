package com.markio520.cloudymusic.data

import com.markio520.cloudymusic.core.OrderSong
import com.markio520.cloudymusic.data.cloud.CloudSyncCoordinator
import com.markio520.cloudymusic.data.local.LocalAudioScanner
import com.markio520.cloudymusic.model.TrackItem
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotEquals
import org.junit.Assert.assertTrue
import org.junit.Test

class CloudyRepositoryTest {
    @Test
    fun importedDocumentsRespectByteLimitsAndOrderKeysOmitPaths() {
        val bytes = "测试".toByteArray()
        assertEquals("测试", bytes.inputStream().readDocumentText(bytes.size))
        assertTrue(runCatching { bytes.inputStream().readDocumentText(bytes.size - 1) }.isFailure)
        val track = TrackItem("local:ms:4", "Sample", "Test", sourceKey = "file:///private/music.wav")
        assertEquals("local:ms:4", CloudSyncCoordinator.sanitizeSongForCloud(track).key)
        assertEquals("' =2+2", PlaylistExporter.escapeCsv(" =2+2"))
        assertEquals("normal", PlaylistExporter.escapeCsv("normal"))
    }

    @Test
    fun importedTrackWithoutSourceKeyRoundTrips() {
        val pending = TrackItem("import:fixture", "NeverFound", "Fixture", sourceId = "import")
        val song = pending.toCloudSong()
        assertEquals(song.source to song.key, com.markio520.cloudymusic.data.local.alternateKey(
            pending.sourceId, pending.sourceKey, pending.identityKey))
        assertEquals(song.key, CloudSyncCoordinator.sanitizeSongForCloud(pending).key)
    }

    @Test
    fun orderIsSourceScopedAndPreservesUnlistedRecordings() {
        val tracks = listOf(
            TrackItem("first", "First", "", sourceId = "one", sourceKey = "7"),
            TrackItem("local:ms:1", "Local", "", sourceKey = "ms:1"),
            TrackItem("last", "Last", "", sourceId = "two", sourceKey = "7"),
        )
        val order = listOf(OrderSong("two", "7"), OrderSong("two", "7"), OrderSong("gone", "1"))
        assertEquals(listOf("last", "first", "local:ms:1"), mergePlaylistOrder(tracks, order))
        assertEquals(tracks.map { it.identityKey }, mergePlaylistOrder(tracks, emptyList()))
    }

    @Test
    fun stalledPageIsDistinctFromAnEmptyTerminalResponse() {
        assertTrue(pageStalled(5, 5, 100))
        assertTrue(pageStalled(5, 5, 1))
        assertTrue(pageStalled(5, 4, 0))
        assertFalse(pageStalled(5, 5, 0))
        assertFalse(pageStalled(5, 6, 1))
    }

    @Test
    fun safKeysAvoidLegacyStringHashCollisions() {
        val first = "content://documents/Aa"
        val second = "content://documents/BB"
        assertEquals(first.hashCode(), second.hashCode())
        val hash = LocalAudioScanner.safKeyHash(first)
        assertEquals(32, hash.length)
        assertEquals(hash, LocalAudioScanner.safKeyHash(first))
        assertNotEquals(hash, LocalAudioScanner.safKeyHash(second))
    }
}
