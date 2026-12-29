package com.markio520.cloudymusic

import com.markio520.cloudymusic.data.PlaylistExporter
import com.markio520.cloudymusic.data.audio.DuplicateCategory
import com.markio520.cloudymusic.data.audio.SmartDuplicateAnalyzer
import com.markio520.cloudymusic.data.audio.SmartDuplicateGroup
import com.markio520.cloudymusic.data.discovery.DiscoveryContext
import com.markio520.cloudymusic.data.discovery.SmartDiscoveryEngine
import com.markio520.cloudymusic.data.discovery.TrackListeningStats
import com.markio520.cloudymusic.data.download.DownloadStatus
import com.markio520.cloudymusic.data.download.orphanCovers
import com.markio520.cloudymusic.data.local.CategorySortFilterPrefs
import com.markio520.cloudymusic.data.local.LibraryManager
import com.markio520.cloudymusic.data.local.LibrarySortField
import com.markio520.cloudymusic.data.sampleSize
import com.markio520.cloudymusic.model.BatchSelectionState
import com.markio520.cloudymusic.model.InstalledSourcePack
import com.markio520.cloudymusic.model.ListSort
import com.markio520.cloudymusic.model.PlaylistItem
import com.markio520.cloudymusic.model.PlaylistRemoveUndo
import com.markio520.cloudymusic.model.PlaylistSort
import com.markio520.cloudymusic.model.TrackItem
import com.markio520.cloudymusic.model.arrangePlaylists
import com.markio520.cloudymusic.model.sortedForView
import com.markio520.cloudymusic.playback.clipping
import com.markio520.cloudymusic.ui.AppOverlay
import com.markio520.cloudymusic.ui.MainUiState
import com.markio520.cloudymusic.ui.screens.AddEntry
import com.markio520.cloudymusic.ui.screens.DownloadsPages
import com.markio520.cloudymusic.ui.screens.DownloadsTab
import com.markio520.cloudymusic.ui.screens.pastedImportError
import com.markio520.cloudymusic.ui.screens.HomeLibrary
import com.markio520.cloudymusic.ui.screens.ListAction
import com.markio520.cloudymusic.ui.screens.addEntry
import com.markio520.cloudymusic.ui.screens.homeLibraryFlow
import com.markio520.cloudymusic.ui.screens.letterSections
import com.markio520.cloudymusic.ui.screens.buildLibraryListing
import com.markio520.cloudymusic.ui.screens.folderParents
import com.markio520.cloudymusic.ui.screens.libraryGridColumns
import com.markio520.cloudymusic.ui.screens.libraryArtists
import com.markio520.cloudymusic.ui.screens.libraryFormats
import com.markio520.cloudymusic.ui.screens.listAction
import com.markio520.cloudymusic.ui.screens.songsToAdd
import java.time.LocalDate
import kotlinx.coroutines.flow.collect
import kotlinx.coroutines.flow.flowOf
import kotlinx.coroutines.async
import kotlinx.coroutines.runBlocking
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotSame
import org.junit.Assert.assertNull
import org.junit.Assert.assertSame
import org.junit.Assert.assertTrue
import org.junit.Test

class LibraryListsTest {
    @Test
    fun collectionIndexesUseTheDisplayedRowsAndGridAdaptsToWidth() {
        val songs = List(24) { i ->
            val prefix = if (i < 12) "A" else "Z"
            TrackItem("id$i", "Title $i", "$prefix Artist $i", album = "$prefix Album $i")
        }
        val extra = com.markio520.cloudymusic.data.local.MediaStoreExtraMetadata(emptyMap(), emptyMap(), emptyMap())
        for (tab in listOf("albums", "artists")) {
            val prefs = CategorySortFilterPrefs(LibrarySortField.TITLE, ascending = true)
            val listing = buildLibraryListing(tab, songs, "", prefs, emptyList(), extra)
            assertEquals(listOf('A' to 0, 'Z' to 12), listing.letters)
        }
        assertEquals(2, libraryGridColumns(360))
        assertEquals(3, libraryGridColumns(640))
        assertEquals(4, libraryGridColumns(800))
        assertEquals(listOf("全部文件夹" to "", "A" to "A", "B" to "A/B"), folderParents("A/B/C"))
    }

    @Test
    fun sortingTurnsAroundAndCountsPlays() {
        fun t(id: String) = TrackItem(id, id, "歌手")
        val saved = listOf(t("b"), t("a"), t("c"))
        fun ids(list: List<TrackItem>) = list.map { it.identityKey }
        assertEquals(listOf("c", "a", "b"), ids(saved.sortedForView(ListSort.SAVED, descending = true)))
        assertEquals(listOf("c", "b", "a"), ids(saved.sortedForView(ListSort.TITLE, descending = true)))
        // Ties keep the saved order either way.
        val counts = mapOf("c" to 3)
        assertEquals(listOf("c", "b", "a"), ids(saved.sortedForView(ListSort.PLAY_COUNT, true, counts)))
        assertEquals(listOf("b", "a", "c"), ids(saved.sortedForView(ListSort.PLAY_COUNT, false, counts)))
    }

    @Test
    fun songsWithoutAYearStayLast() {
        val songs = listOf("x", "old", "new").map { TrackItem(it, it, "歌手") }
        val years = mapOf("old" to 1999, "new" to 2024)
        fun sorted(ascending: Boolean) = LibraryManager.sortAndFilterTracks(
            songs, CategorySortFilterPrefs(LibrarySortField.YEAR, ascending), trackYears = years,
        ).map { it.identityKey }
        assertEquals(listOf("old", "new", "x"), sorted(true))
        assertEquals(listOf("new", "old", "x"), sorted(false))
    }

    @Test
    fun aLinkAloneIsExplained() {
        assertTrue(pastedImportError("分享歌单 https://music.example/playlist?id=1", "").contains("只认出了链接"))
        assertEquals("没有可导入的曲目", pastedImportError("说明文字", "没有可导入的曲目"))
    }

    private fun song(key: String, title: String = key, artist: String = "歌手", format: String = "") =
        TrackItem(key, title, artist, format = format, addedAt = 0L)

    @Test
    fun namesAreFiledByPinyinTogetherWithLatinOnes() {
        val order = LibraryManager.nameOrder()
        assertEquals(listOf("阿", "北", "B", "张", "3 Doors"), listOf("3 Doors", "张", "B", "阿", "北").sortedWith(order).let {
            // Within one letter both scripts stand side by side; which comes first is up to the system.
            it.take(1) + it.subList(1, 3).sortedBy { name -> name == "B" } + it.drop(3)
        })
        assertEquals(listOf('Z', 'B', 'A', '#', '#'), listOf("张学友", "beyond", "  Adele", "3 Doors", "").map(LibraryManager::nameLetter))
    }

    @Test
    fun aDuetCountsForBothArtists() {
        val artists = libraryArtists(
            listOf(song("1", artist = "周南/白鸟乐队"), song("2", artist = "周南"), song("3", artist = "AC/DC"), song("4", artist = "Simon & Garfunkel")),
            byName = true,
        )
        assertEquals(mapOf("周南" to 2, "白鸟乐队" to 1, "AC/DC" to 1, "Simon & Garfunkel" to 1), artists.associate { it.name to it.tracks.size })
        assertEquals(listOf("周南", "R&B 群"), SmartDiscoveryEngine.splitArtists("周南、R&B 群"))
    }

    @Test
    fun onlyFormatsInTheLibraryAreOffered() {
        val songs = listOf("FLAC", "opus", "OPUS", "", "unknown").mapIndexed { i, f -> song("$i", format = f) }
        assertEquals(listOf("OPUS", "FLAC"), libraryFormats(songs))
    }

    @Test
    fun lettersPointToTheirFirstSong() {
        val songs = LibraryManager.sortAndFilterTracks(
            (1..30).map { song("a$it", "阿$it") } + (1..30).map { song("z$it", "张$it") },
            CategorySortFilterPrefs(sortField = LibrarySortField.TITLE, ascending = true),
        )
        assertEquals(listOf('A' to 0, 'Z' to 30), letterSections(songs, LibrarySortField.TITLE))
        assertTrue(letterSections(songs, LibrarySortField.ADDED_AT).isEmpty())
        assertTrue(letterSections(songs.take(50), LibrarySortField.TITLE).isEmpty())
    }

    @Test
    fun songsSortByPlayCount() {
        val sorted = LibraryManager.sortAndFilterTracks(
            listOf(song("a"), song("b"), song("c")),
            CategorySortFilterPrefs(sortField = LibrarySortField.PLAY_COUNT, ascending = false),
            playCounts = mapOf("c" to 9, "a" to 2),
        )
        assertEquals(listOf("c", "a", "b"), sorted.map { it.identityKey })
    }

    @Test
    fun songsCanBeAddedToEveryOwnPlaylist() {
        assertEquals(AddEntry.EMPTY, addEntry(isEditable = true, songs = 0, reordering = false))
        assertEquals(AddEntry.BAR, addEntry(isEditable = true, songs = 3, reordering = false))
        assertEquals(AddEntry.NONE, addEntry(isEditable = false, songs = 3, reordering = false))
        assertEquals(AddEntry.NONE, addEntry(isEditable = true, songs = 3, reordering = true))
        val library = listOf(song("a"), song("b"), song("c"))
        assertEquals(listOf("c", "a"), songsToAdd(library, listOf("c", "b", "a", "c", "gone"), setOf("b")).map { it.identityKey })
    }

    @Test
    fun rangesAndTheOppositeCanBeSelected() {
        val songs = ('a'..'f').map { song("$it") }
        val range = BatchSelectionState().toggle("e").selectRange(songs, "b")
        assertEquals(setOf("b", "c", "d", "e"), range.selectedKeys)
        assertEquals(setOf("a", "f"), range.invert(songs).selectedKeys)
        assertEquals(setOf("c"), BatchSelectionState().selectRange(songs, "c").selectedKeys)
    }

    @Test
    fun playlistsSortBelowThePinnedOnes() {
        fun list(id: String, name: String, updated: Long, pinned: Long = 0) = PlaylistItem(id, name, createdAt = 0, updatedAt = updated, pinnedAt = pinned)
        val lists = listOf(list("1", "张", 3), list("2", "阿", 1), list("3", "北", 2, pinned = 5), list("4", "车", 9))
        fun ids(sort: PlaylistSort) = arrangePlaylists(lists, sort, listOf("2", "1")).map { it.id }
        assertEquals(listOf("3", "4", "1", "2"), ids(PlaylistSort.RECENT))
        assertEquals(listOf("3", "2", "4", "1"), ids(PlaylistSort.NAME))
        assertEquals(listOf("3", "4", "2", "1"), ids(PlaylistSort.MANUAL))
        val songs = listOf(song("x", "张"), song("y", "阿"))
        assertSame(songs, songs.sortedForView(ListSort.SAVED))
        assertEquals(listOf("y", "x"), songs.sortedForView(ListSort.TITLE).map { it.identityKey })
    }

    @Test
    fun aDeletedPlaylistLeavesNoPageAndNoUndoBehind() {
        val gone = PlaylistItem("gone", "旧")
        val other = PlaylistItem("other", "别的")
        val open = MainUiState(playlists = listOf(gone, other)).openDetail(other, listOf(song("o")), null)
            .push(AppOverlay.MUSIC_DETAIL).openDetail(gone, listOf(song("g")), null)
            .copy(playlistRemoveUndo = PlaylistRemoveUndo("gone", song("g"), 0, null, null))
        val after = open.withoutPlaylist("gone")
        assertEquals(listOf(other), after.playlists)
        assertEquals("other", after.activePlaylist?.id)
        assertNull(after.playlistRemoveUndo)
        assertEquals(1, after.overlayStack.count { it == AppOverlay.PLAYLIST_DETAIL })
        // Deleted from the list, with another playlist open: that one stays as it is.
        val elsewhere = MainUiState(playlists = listOf(gone, other)).openDetail(other, listOf(song("o")), null).withoutPlaylist("gone")
        assertEquals("other", elsewhere.activePlaylist?.id)
        assertEquals(AppOverlay.PLAYLIST_DETAIL, elsewhere.activeOverlay)
    }

    @Test
    fun playCountsDoNotRebuildTheSearchIndex() {
        val songs = listOf(song("a", "晴天"), song("b", "雨天"))
        val before = DiscoveryContext(songs, statsByTrackId = mapOf("a" to TrackListeningStats(playCount = 1)))
        val index = before.searchIndex
        val played = DiscoveryContext(songs, setOf("a"), mapOf("a" to TrackListeningStats(playCount = 2))).keepingIndexOf(before)
        assertSame(index, played.searchIndex)
        assertEquals(2, played.statsOf(songs[0]).playCount)
        val moved = DiscoveryContext(songs, statsByTrackId = mapOf("a" to TrackListeningStats(folderPath = "Music"))).keepingIndexOf(played)
        assertNotSame(index, moved.searchIndex)
        assertNotSame(index, DiscoveryContext(songs.toList() + song("c")).keepingIndexOf(before).searchIndex)
    }

    @Test
    fun theHomePageLooksAtTheLibraryOncePerChange() = runBlocking {
        val library = listOf(song("a"))
        var runs = 0
        // The same list again, as after a heart or a play.
        homeLibraryFlow(flowOf(library, library, library), flowOf(LocalDate.of(2026, 12, 25))) { runs++; HomeLibrary() }.collect()
        assertEquals(1, runs)
    }

    @Test
    fun theDownloadPageGoesBackToWhereTheCacheWasOpened() {
        val cache = DownloadsPages(DownloadsTab.COMPLETED).openCache()
        assertEquals(DownloadsTab.CACHE, cache.current)
        assertEquals(DownloadsTab.COMPLETED, cache.back()?.current)
        assertNull(cache.back()?.back())
        // Opened from 设置: back leaves the page.
        assertNull(DownloadsPages(cache = true).back())
    }

    @Test
    fun oneButtonActsOnTheWholeDownloadList() {
        assertEquals(ListAction.PAUSE, listAction(listOf(DownloadStatus.FAILED, DownloadStatus.FAILED, DownloadStatus.QUEUED)))
        assertEquals(ListAction.RETRY, listAction(listOf(DownloadStatus.FAILED, DownloadStatus.FAILED, DownloadStatus.PAUSED)))
        assertEquals(ListAction.RESUME, listAction(listOf(DownloadStatus.FAILED, DownloadStatus.PAUSED)))
        assertNull(listAction(listOf(DownloadStatus.FAILED)))
    }

    @Test
    fun coversNoSongNeedsAreFound() {
        assertEquals(listOf("c.jpg"), orphanCovers(listOf("a.jpg", "b.png", "c.jpg"), used = setOf("a.jpg"), taskIds = setOf("b")))
    }

    @Test
    fun songsOfARemovedSourceSaySo() {
        val pack = InstalledSourcePack("p", "包", "1", "", "", "", true,
            childrenJson = """[{"id":"a","sourceId":"one"},{"id":"b","sourceId":"two"}]""")
        assertEquals(listOf("one", "two"), pack.sourceIds)
        val online = song("src:3:one:k").copy(sourceId = "one", rawSourceJson = "{}")
        assertFalse(online.sourceMissing(setOf("one")))
        assertTrue(online.sourceMissing(setOf("two")))
        assertFalse(online.sourceMissing(null))
        assertFalse(online.copy(uri = "file:///a").sourceMissing(emptySet()))
    }

    @Test
    fun onlyIdenticalFilesAreHandledInOneGo() {
        val a = song("a", format = "FLAC").copy(uri = "content://1")
        val b = song("b", format = "MP3").copy(uri = "content://1")
        val groups = listOf(
            SmartDuplicateGroup("g1", DuplicateCategory.EXACT_FILE, "", listOf(b, a)),
            SmartDuplicateGroup("g2", DuplicateCategory.SAME_TITLE_DIFF_ARTIST, "", listOf(song("c"), song("d"))),
        )
        assertEquals(listOf("b"), SmartDuplicateAnalyzer.redundantCopies(groups).map { it.identityKey })
    }

    @Test
    fun aLongPlaylistDoesNotGoToTheClipboard() {
        assertTrue(PlaylistExporter.fitsClipboard("晴天".repeat(1000)))
        assertFalse(PlaylistExporter.fitsClipboard("晴天".repeat(40_000)))
    }

    @Test
    fun ownCoversAreReadNoLargerThanNeeded() {
        assertEquals(listOf(1, 1, 2, 4), listOf(900 to 900, 2000 to 3000, 2048 to 3000, 4096 to 8000).map { (w, h) -> sampleSize(w, h, 1024) })
    }

    @Test
    fun aSongOfAnAlbumFilePlaysOnlyItsPart() {
        assertNull(song("a").clipping())
        val part = song("a").copy(startMs = 240_200L, endMs = 300_000L).clipping()!!
        assertEquals(240_200L to 300_000L, part.startPositionMs to part.endPositionMs)
        // The last one runs to the end of the file.
        assertEquals(androidx.media3.common.C.TIME_END_OF_SOURCE, song("a").copy(startMs = 5L).clipping()!!.endPositionMs)
    }

    @Test
    fun requestsToARemovedSourceStop() = runBlocking {
        val asked = kotlinx.coroutines.CompletableDeferred<Unit>()
        val scope = kotlinx.coroutines.CoroutineScope(coroutineContext + kotlinx.coroutines.SupervisorJob())
        val streams = com.markio520.cloudymusic.playback.QueueStreams(scope) { asked.complete(Unit); kotlinx.coroutines.awaitCancellation() }
        val waiting = async { streams.get(song("a").copy(rawSourceJson = "{}")) }
        asked.await()
        streams.clear(cancel = true)
        assertNull(kotlinx.coroutines.withTimeout(2_000) { waiting.await() })
        scope.coroutineContext[kotlinx.coroutines.Job]!!.cancel()
    }
}
