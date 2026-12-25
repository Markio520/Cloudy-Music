package com.markio520.cloudymusic

import com.markio520.cloudymusic.model.AudioQualityPreference
import com.markio520.cloudymusic.model.TrackItem
import com.markio520.cloudymusic.model.dailyRecommendations
import com.markio520.cloudymusic.model.librarySource
import com.markio520.cloudymusic.ui.components.listBadge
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

    @Test
    fun libraryArtistsSortByNameWithUnknownLastAndCountAlbums() {
        val tracks = listOf(
            TrackItem("local:ms:1", "A", "周南", album = "慢慢", coverUri = "file:///c1"),
            TrackItem("local:ms:2", "B", "", album = "未知专辑"),
            TrackItem("local:ms:3", "C", "白鸟乐队", album = "潮汐"),
            TrackItem("local:ms:4", "D", "白鸟乐队", album = "海"),
            TrackItem("local:ms:5", "E", "白鸟乐队", album = "潮汐", coverUri = "file:///c3"),
        )
        val byName = com.markio520.cloudymusic.ui.screens.libraryArtists(tracks, byName = true)
        // Filed by pinyin: 白 before 周.
        assertEquals(listOf("白鸟乐队", "周南", "未知歌手"), byName.map { it.name })
        val birds = byName.first { it.name == "白鸟乐队" }
        assertEquals(3, birds.tracks.size)
        assertEquals(2, birds.albumCount)
        assertEquals("file:///c3", birds.avatarUri)
        assertEquals(0, byName.last().albumCount)
        // Without name sort the order of the (already sorted) track list is kept.
        assertEquals(listOf("周南", "未知歌手", "白鸟乐队"), com.markio520.cloudymusic.ui.screens.libraryArtists(tracks, byName = false).map { it.name })
    }

    @Test
    fun librarySortLabelsFollowDesign() {
        val defaults = com.markio520.cloudymusic.data.local.CategorySortFilterPrefs()
        assertEquals("添加时间", com.markio520.cloudymusic.ui.screens.librarySortLabel("songs", defaults, false))
        assertEquals("最近添加", com.markio520.cloudymusic.ui.screens.librarySortLabel("albums", defaults, false))
        assertEquals("按名称", com.markio520.cloudymusic.ui.screens.librarySortLabel("artists", defaults, true))
    }

    @Test
    fun listBadgeOnlyTagsLosslessAndUnmatched() {
        val mp3 = TrackItem("local:ms:1", "A", "X", uri = "content://1", format = "MP3", bitrateKbps = 320)
        val flac = mp3.copy(format = "FLAC", bitrateKbps = 900, sampleRateHz = 44_100)
        val hiRes = flac.copy(sampleRateHz = 96_000)
        assertEquals("HQ", mp3.qualityBadge)
        assertEquals(null, mp3.listBadge())
        assertEquals("SQ", flac.listBadge())
        assertEquals("Hi-Res", hiRes.listBadge())
        assertEquals("1 小时 2 分", com.markio520.cloudymusic.ui.components.formatTotalLength(3_720_000L))
        assertEquals("42 分钟", com.markio520.cloudymusic.ui.components.formatTotalLength(42 * 60_000L))
    }
}
