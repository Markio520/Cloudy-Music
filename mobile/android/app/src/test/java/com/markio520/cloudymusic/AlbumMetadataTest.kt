package com.markio520.cloudymusic

import com.markio520.cloudymusic.data.discovery.DiscoveryContext
import com.markio520.cloudymusic.data.discovery.SmartDiscoveryEngine
import com.markio520.cloudymusic.data.discovery.TrackListeningStats
import com.markio520.cloudymusic.data.local.CategorySortFilterPrefs
import com.markio520.cloudymusic.data.local.LibraryManager
import com.markio520.cloudymusic.data.local.LibrarySortField
import com.markio520.cloudymusic.data.local.MediaStoreExtraMetadata
import com.markio520.cloudymusic.model.TrackItem
import com.markio520.cloudymusic.model.albumsMatching
import com.markio520.cloudymusic.ui.MusicPage
import com.markio520.cloudymusic.ui.screens.buildLibraryListing
import com.markio520.cloudymusic.ui.screens.libraryArtists
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

class AlbumMetadataTest {
    private fun song(id: String, artist: String, disc: Int, number: Int) = TrackItem(
        identityKey = id, title = id, artist = artist, album = "同名",
        discNumber = disc, trackNumber = number, albumArtist = "群星", year = 2024,
    )

    @Test
    fun albumCreditUnitesDiscsAndKeepsNamesakesSeparateThroughoutNavigation() {
        val first = song("z", "甲", 1, 1).copy(coverUri = "content://media/x#cloudy-audio-cover:42")
        val second = song("y", "乙", 1, 2)
        val last = song("a", "丙", 2, 1).copy(coverUri = "content://media/y#cloudy-audio-cover:43")
        val other = first.copy(identityKey = "other", albumArtist = "甲")
        val rows = listOf(last, other, second, first)
        val summary = rows.albumsMatching(listOf(second)).single()
        val expected = listOf(first, second, last)
        assertEquals(expected, summary.tracks)
        val page = MusicPage.Album(summary)
        assertEquals(page, MusicPage.Album(last))
        val context = DiscoveryContext(rows, statsByTrackId = mapOf(last.identityKey to TrackListeningStats(playCount = 3)))
        assertEquals(3, context.statsOf(last).playCount)
        val album = requireNotNull(SmartDiscoveryEngine.buildAlbumDetailByTitleAndArtist(
            page.name, page.artist, context, page.mediaAlbumId,
        ))
        assertTrue(album.isCompilation)
        assertEquals(2024, album.year)
        assertEquals(expected, album.allTracks)
        assertEquals(2, SmartDiscoveryEngine.searchEnhanced("同名", context).albums.size)
        assertEquals(2, libraryArtists(rows, true).single { it.name == "甲" }.albumCount)
        for (field in listOf(LibrarySortField.ALBUM, LibrarySortField.ALBUM_TRACK_ORDER)) {
            val sorted = LibraryManager.sortAndFilterTracks(rows, CategorySortFilterPrefs(field, true))
            assertEquals(expected, sorted.filter { it.albumArtist == "群星" })
        }
    }

    @Test
    fun extraMetadataReachesLegacyRowsAndYearSortAlsoUsesEmbeddedTags() {
        val legacy = TrackItem("old", "甲", "甲", "同名")
        val extra = MediaStoreExtraMetadata(
            emptyMap(), emptyMap(), trackNumbers = mapOf("old" to 3), years = mapOf("old" to 2018),
            discNumbers = mapOf("old" to 2), albumArtists = mapOf("old" to "群星"),
        )
        val recent = song("new", "乙", 1, 2)
        val listing = buildLibraryListing(
            "albums", listOf(recent, legacy), "", CategorySortFilterPrefs(LibrarySortField.YEAR, true), emptyList(), extra,
        )
        val filled = legacy.copy(discNumber = 2, trackNumber = 3, year = 2018, albumArtist = "群星")
        assertEquals(listOf(filled, recent), listing.tracks)
        assertEquals(listOf(recent, filled), listing.albums.single().tracks)
    }

    @Test
    fun primaryArtistUnitesCollaborationsAndLegacyUnknownNamesShareOneAvatar() {
        val single = TrackItem("s", "甲", "主唱", "合作")
        val duet = single.copy(identityKey = "d", artist = "主唱 / 嘉宾")
        val rows = listOf(single, duet)
        assertEquals("主唱", rows.albumsMatching(rows).single().artist)
        assertEquals(MusicPage.Album(single), MusicPage.Album(duet))
        val unknown = listOf("", "<unknown>", "未知艺术家", "未知歌手").mapIndexed { i, name ->
            single.copy(identityKey = i.toString(), artist = name, coverUri = "file:///art.png")
        }
        val groups = libraryArtists(unknown + single, true)
        assertEquals(listOf("主唱", "未知歌手"), groups.map { it.name })
        assertEquals(4, groups.last().tracks.size)
        assertEquals("", groups.last().avatarUri)
    }
}
