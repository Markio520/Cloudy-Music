package com.markio520.cloudymusic

import com.markio520.cloudymusic.model.AudioQualityPreference
import com.markio520.cloudymusic.model.TrackItem
import com.markio520.cloudymusic.model.dailyRecommendations
import com.markio520.cloudymusic.model.librarySource
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNotEquals
import org.junit.Test
import java.time.LocalDate

class LibraryDiscoveryTest {
    @Test
    fun dailySelectionDoesNotDependOnHistoryOrder() {
        val tracks = (1..30).map { TrackItem("local:ms:$it", "Track $it", "Artist") }
        val day = LocalDate.of(2026, 12, 22)
        val today = dailyRecommendations(tracks, day)
        assertEquals(6, today.distinctBy { it.identityKey }.size)
        assertEquals(today, dailyRecommendations(tracks.reversed(), day))
        assertNotEquals(today, dailyRecommendations(tracks, day.plusDays(1)))
        assertEquals(tracks.take(2).toSet(), dailyRecommendations(tracks.take(2), day).toSet())
        assertEquals(emptyList<TrackItem>(), dailyRecommendations(emptyList(), day))
    }

    @Test
    fun librarySourceUsesImportMethodRegardlessOfFormatOrProvider() {
        val scanned = TrackItem("local:ms:3", "Track", "Artist", format = "FLAC")
        val imported = scanned.copy(identityKey = "local:saf:9e01", uri = "content://example/3")
        assertEquals("本机扫描", scanned.librarySource())
        assertEquals("手动导入", imported.librarySource())
        assertEquals(imported.librarySource(), imported.copy(format = "MP3").librarySource())
        assertEquals("其他来源", scanned.copy(identityKey = "local:other:4").librarySource())
    }

    @Test
    fun legacyAudioChoiceMapsToSupportedQuality() {
        assertEquals(AudioQualityPreference.HIGH_QUALITY, AudioQualityPreference.fromStorage("STANDARD"))
        assertEquals(AudioQualityPreference.HIGH_QUALITY, AudioQualityPreference.fromStorage("high_quality"))
        assertEquals(AudioQualityPreference.LOSSLESS_FIRST, AudioQualityPreference.fromStorage("LOSSLESS_FIRST"))
    }
}
