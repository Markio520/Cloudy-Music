package com.markio520.cloudymusic

import com.markio520.cloudymusic.data.local.CategorySortFilterPrefs
import com.markio520.cloudymusic.data.local.KeyValueStore
import com.markio520.cloudymusic.data.local.LibraryManager
import com.markio520.cloudymusic.data.local.LibraryQualityFilter
import com.markio520.cloudymusic.data.local.LibrarySortField
import com.markio520.cloudymusic.data.local.ScanFolderEntry
import com.markio520.cloudymusic.data.local.ScanResultStats
import com.markio520.cloudymusic.data.local.ScanIndex
import com.markio520.cloudymusic.data.local.changedScanRows
import com.markio520.cloudymusic.model.TrackItem
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertTrue
import org.junit.Test

class LibraryManagerTest {

    @Test
    fun scanDefaultsAndSizeRulesRespectSavedChoicesAndUnknownProviderSizes() {
        val store = InMemoryKvStore()
        assertEquals(30, LibraryManager.loadScanConfig(store).minDurationSec)
        for (sec in listOf(0, 5, 30, 85)) {
            LibraryManager.saveMinDurationSec(store, sec)
            assertEquals(sec, LibraryManager.loadScanConfig(store).minDurationSec)
        }
        LibraryManager.saveMinFileSizeKb(store, 512)
        val kb = LibraryManager.loadScanConfig(store).minFileSizeKb
        assertEquals(512, kb)
        assertTrue(LibraryManager.isSizeEligible(null, kb))
        assertTrue(LibraryManager.isSizeEligible(512L * 1024, kb))
        assertFalse(LibraryManager.isSizeEligible(512L * 1024 - 1, kb))
        assertTrue(LibraryManager.isSizeEligible(1, 0))
        assertFalse(LibraryManager.isSizeEligible(1024, Int.MAX_VALUE))
    }

    @Test
    fun incrementalScanRequiresKnownStableMetadataAndFullScanAlwaysReprobes() {
        val existing = track("local:ms:42", "original")
        val index = ScanIndex(mapOf(existing.uri to existing), 12_000L)
        assertEquals(existing, index.cached(existing.uri, 10_000L))
        assertEquals(null, index.cached(existing.uri, 11_500L))
        assertEquals(null, index.cached(existing.uri, 0L))
        assertEquals(null, index.cached("content://other", 10_000L))
        assertEquals(null, ScanIndex().cached(existing.uri, 10_000L))
    }

    @Test
    fun incrementalWriteSkipsUnchangedScansAndRetainsLocalLyrics() {
        val old = track("local:saf:42", "original").copy(lyricsText = "manual")
        val scan = old.copy(addedAt = 5000L, lyricsText = "")
        val fresh = track("local:ms:17", "new")
        val before = mapOf(old.identityKey to old)
        assertTrue(changedScanRows(listOf(scan), before).isEmpty())
        val edited = scan.copy(durationMs = scan.durationMs + 1000L)
        assertEquals(listOf(edited, fresh), changedScanRows(listOf(edited, fresh), before))
        assertEquals(listOf(scan.copy(lyricsText = "new")), changedScanRows(listOf(scan.copy(lyricsText = "new")), before))
    }

    private class InMemoryKvStore : KeyValueStore {
        private val map = mutableMapOf<String, String>()
        override fun get(key: String, default: String): String = map[key] ?: default
        override fun put(key: String, value: String) {
            map[key] = value
        }
    }

    private fun track(
        id: String,
        title: String,
        artist: String = "Artist",
        album: String = "Album",
        durationMs: Long = 200_000L,
        uri: String = "file:///storage/emulated/0/Music/$id.flac",
        format: String = "FLAC",
        bitrateKbps: Int = 1000,
        sampleRateHz: Int = 44_100,
        addedAt: Long = 1_000L,
    ): TrackItem = TrackItem(
        identityKey = id,
        title = title,
        artist = artist,
        album = album,
        durationMs = durationMs,
        uri = uri,
        format = format,
        bitrateKbps = bitrateKbps,
        sampleRateHz = sampleRateHz,
        addedAt = addedAt,
    )

    // =========================================================================
    // L01: Folder Tree Browsing Tests
    // =========================================================================

    @Test
    fun folderNamesDistinguishLiteralPathsFromUriEncoding() {
        fun folder(uri: String) = LibraryManager.resolveTrackFolderPath(track("local:1", "A", uri = uri))
        assertEquals("Music/A+B", folder("FiLe:///storage/emulated/0/Music/A+B/song.flac?next=/other"))
        assertEquals("Music/A+B", folder("file:///sdcard/Music/A%2BB/song.flac"))
        assertEquals("Music/A+B", folder("content://files/document/primary%3AMusic%2FA+B%2Fsong.flac"))
        assertEquals("Music/A B", folder("file:///storage/emulated/0/Music/A%20B/song.flac"))
        assertEquals("Music/A%20B", folder("/storage/emulated/0/Music/A%20B/song.flac"))
        assertEquals("Music/A+B", LibraryManager.normalizeFolderPath("FiLe:///sdcard/Music/A+B/"))
        assertEquals("sdcard2/Music", LibraryManager.normalizeFolderPath("/sdcard2/Music/"))
    }

    @Test
    fun buildFolderTree_buildsHierarchyCountsAndNavigation() {
        val t1 = track(
            id = "local:ms:1",
            title = "晴天",
            artist = "周杰伦",
            uri = "content://media/external/audio/media/1",
        )
        val t2 = track(
            id = "local:ms:2",
            title = "夜曲",
            artist = "周杰伦",
            uri = "content://media/external/audio/media/2",
        )
        val t3 = track(
            id = "local:saf:3",
            title = "Bohemian Rhapsody",
            artist = "Queen",
            uri = "content://com.android.externalstorage.documents/tree/primary%3AMusic/document/primary%3AMusic%2FRock%2FQueen%2Fbohemian.flac",
        )
        val t4 = track(
            id = "local:file:4",
            title = "Root Song",
            uri = "file:///storage/emulated/0/Music/root_song.mp3",
        )

        val folderMap = mapOf(
            "local:ms:1" to "Music/Mandopop/Jay/",
            "local:ms:2" to "Music/Mandopop/Jay/",
        )

        val root = LibraryManager.buildFolderTree(listOf(t1, t2, t3, t4), folderMap)

        assertEquals("", root.path)
        assertEquals(4, root.trackCount)
        assertEquals(1, root.subFolders.size)

        val musicNode = LibraryManager.findFolder(root, "Music")
        assertNotNull(musicNode)
        assertEquals(4, musicNode!!.trackCount)
        assertEquals(1, musicNode.tracks.size)
        assertEquals("local:file:4", musicNode.tracks.first().identityKey)
        assertEquals(2, musicNode.subFolders.size)

        val (subFolders, directTracks) = LibraryManager.getFolderContents(root, "Music/Mandopop/Jay")
        assertTrue(subFolders.isEmpty())
        assertEquals(2, directTracks.size)

        val allUnderMusic = LibraryManager.collectAllTracks(musicNode)
        assertEquals(4, allUnderMusic.size)

        assertEquals("Music/Mandopop", LibraryManager.getParentFolderPath("Music/Mandopop/Jay"))
        assertEquals("Music", LibraryManager.getParentFolderPath("Music/Mandopop"))
        assertEquals("", LibraryManager.getParentFolderPath("Music"))
        assertEquals("", LibraryManager.getParentFolderPath(""))

        val searchResults = LibraryManager.searchInFolder(musicNode, "Queen")
        assertEquals(1, searchResults.size)
        assertEquals("local:saf:3", searchResults.first().identityKey)
    }

    // =========================================================================
    // L02: Scan Management Tests
    // =========================================================================

    @Test
    fun scanFilters_excludeFoldersAndShortTracksAccurately() {
        assertTrue(LibraryManager.isFolderExcluded("Music/Recordings/2026", setOf("Recordings")))
        assertTrue(LibraryManager.isFolderExcluded("Music/Temp/Drafts", setOf("Music/Temp")))
        assertFalse(LibraryManager.isFolderExcluded("Music/Mandopop", setOf("Music/Temp", "Recordings")))

        assertTrue(LibraryManager.isDurationEligible(5_000L, 5))
        assertFalse(LibraryManager.isDurationEligible(4_999L, 5))
        assertTrue(LibraryManager.isDurationEligible(500L, 0))

        val tracks = listOf(
            track("1", "Normal Song", durationMs = 180_000L),
            track("2", "Short Beep", durationMs = 2_000L),
            track("3", "Voice Memo", durationMs = 120_000L),
        )
        val pathMap = mapOf(
            "1" to "Music/Albums",
            "2" to "Music/Albums",
            "3" to "Music/Recordings",
        )

        val result = LibraryManager.filterScannedTracks(
            candidates = tracks,
            folderPathMap = pathMap,
            excludedFolders = setOf("Recordings"),
            minDurationSec = 10,
        )

        assertEquals(1, result.accepted.size)
        assertEquals("1", result.accepted.first().identityKey)
        assertEquals(1, result.skippedShort)
        assertEquals(1, result.skippedExcluded)
    }

    @Test
    fun scanConfig_persistsAndRoundTripsViaKvStore() {
        val store = InMemoryKvStore()

        val f1 = ScanFolderEntry(
            uri = "content://com.android.externalstorage.documents/tree/primary%3AMusic",
            displayName = "Music",
            enabled = true,
            permissionValid = true,
            trackCount = 42,
        )
        val f2 = ScanFolderEntry(
            uri = "content://com.android.externalstorage.documents/tree/primary%3ADownload",
            displayName = "Download",
            enabled = false,
            permissionValid = false,
            trackCount = 3,
        )

        LibraryManager.addOrUpdateScanFolder(store, f1)
        LibraryManager.addOrUpdateScanFolder(store, f2)
        LibraryManager.addExcludedFolder(store, "Recordings")
        LibraryManager.addExcludedFolder(store, "Music/Temp/")
        LibraryManager.saveMinDurationSec(store, 15)
        LibraryManager.saveLastScanStats(
            store,
            ScanResultStats(
                scannedAt = 1_700_000_000_000L,
                totalFound = 50,
                added = 12,
                updated = 3,
                skippedShort = 4,
                skippedExcluded = 2,
                invalidPermissionCount = 1,
            ),
        )

        val loaded = LibraryManager.loadScanConfig(store)
        assertEquals(2, loaded.folders.size)
        assertEquals("Music", loaded.folders[0].displayName)
        assertFalse(loaded.folders[1].permissionValid)
        assertEquals(setOf("Recordings", "Music/Temp"), loaded.excludedFolders)
        assertEquals(15, loaded.minDurationSec)
        assertNotNull(loaded.lastStats)
        assertEquals(12, loaded.lastStats!!.added)
        assertEquals(1, loaded.lastStats!!.invalidPermissionCount)

        // Remove folder from list
        LibraryManager.removeScanFolder(store, f2.uri)
        val afterRemove = LibraryManager.loadScanConfig(store)
        assertEquals(1, afterRemove.folders.size)
        assertEquals(f1.uri, afterRemove.folders.first().uri)
    }

    // =========================================================================
    // L03: Sorting, Filtering & Per-Category Persistence Tests
    // =========================================================================

    @Test
    fun sortAndFilterTracks_supportsAll8FieldsQualityAndFormat() {
        val tA = track(
            id = "a",
            title = "Alpha",
            artist = "Zed",
            album = "BetaAlbum",
            durationMs = 120_000L,
            format = "MP3",
            bitrateKbps = 320,
            sampleRateHz = 44_100,
            addedAt = 100L,
        )
        val tB = track(
            id = "b",
            title = "Bravo",
            artist = "Amy",
            album = "AlphaAlbum",
            durationMs = 300_000L,
            format = "FLAC",
            bitrateKbps = 1100,
            sampleRateHz = 44_100,
            addedAt = 300L,
        )
        val tC = track(
            id = "c",
            title = "Charlie",
            artist = "Amy",
            album = "AlphaAlbum",
            durationMs = 200_000L,
            format = "FLAC",
            bitrateKbps = 2800,
            sampleRateHz = 96_000,
            addedAt = 200L,
        )

        val tracks = listOf(tA, tB, tC)
        val recentPlayTimes = mapOf("a" to 500L, "b" to 100L, "c" to 900L)
        val fileSizes = mapOf("a" to 5_000_000L, "b" to 30_000_000L, "c" to 80_000_000L)
        val trackNumbers = mapOf("a" to 1, "b" to 2, "c" to 1)

        // 1. TITLE asc / desc
        assertEquals(
            listOf("a", "b", "c"),
            LibraryManager.sortAndFilterTracks(tracks, CategorySortFilterPrefs(LibrarySortField.TITLE, true))
                .map { it.identityKey },
        )
        assertEquals(
            listOf("c", "b", "a"),
            LibraryManager.sortAndFilterTracks(tracks, CategorySortFilterPrefs(LibrarySortField.TITLE, false))
                .map { it.identityKey },
        )

        // 2. ARTIST asc
        assertEquals(
            listOf("b", "c", "a"),
            LibraryManager.sortAndFilterTracks(tracks, CategorySortFilterPrefs(LibrarySortField.ARTIST, true))
                .map { it.identityKey },
        )

        // 3. ALBUM asc (with trackNumber tie-breaker)
        assertEquals(
            listOf("c", "b", "a"),
            LibraryManager.sortAndFilterTracks(
                tracks,
                CategorySortFilterPrefs(LibrarySortField.ALBUM, true),
                trackNumbers = trackNumbers,
            ).map { it.identityKey },
        )

        // 4. ADDED_AT desc
        assertEquals(
            listOf("b", "c", "a"),
            LibraryManager.sortAndFilterTracks(tracks, CategorySortFilterPrefs(LibrarySortField.ADDED_AT, false))
                .map { it.identityKey },
        )

        // 5. FILE_SIZE desc
        assertEquals(
            listOf("c", "b", "a"),
            LibraryManager.sortAndFilterTracks(
                tracks,
                CategorySortFilterPrefs(LibrarySortField.FILE_SIZE, false),
                trackFileSizes = fileSizes,
            ).map { it.identityKey },
        )

        // 6. DURATION asc
        assertEquals(
            listOf("a", "c", "b"),
            LibraryManager.sortAndFilterTracks(tracks, CategorySortFilterPrefs(LibrarySortField.DURATION, true))
                .map { it.identityKey },
        )

        // 7. RECENT_PLAYED desc
        assertEquals(
            listOf("c", "a", "b"),
            LibraryManager.sortAndFilterTracks(
                tracks,
                CategorySortFilterPrefs(LibrarySortField.RECENT_PLAYED, false),
                recentPlayTimes = recentPlayTimes,
            ).map { it.identityKey },
        )

        // 8. ALBUM_TRACK_ORDER asc (AlphaAlbum track 1=c, track 2=b, then BetaAlbum track 1=a)
        assertEquals(
            listOf("c", "b", "a"),
            LibraryManager.sortAndFilterTracks(
                tracks,
                CategorySortFilterPrefs(LibrarySortField.ALBUM_TRACK_ORDER, true),
                trackNumbers = trackNumbers,
            ).map { it.identityKey },
        )

        // Quality filter: LOSSLESS -> b, c; HI_RES -> c
        assertEquals(
            setOf("b", "c"),
            LibraryManager.sortAndFilterTracks(
                tracks,
                CategorySortFilterPrefs(qualityFilter = LibraryQualityFilter.LOSSLESS),
            ).map { it.identityKey }.toSet(),
        )
        assertEquals(
            listOf("c"),
            LibraryManager.sortAndFilterTracks(
                tracks,
                CategorySortFilterPrefs(qualityFilter = LibraryQualityFilter.HI_RES),
            ).map { it.identityKey },
        )

        // Format filter: MP3 -> a
        assertEquals(
            listOf("a"),
            LibraryManager.sortAndFilterTracks(
                tracks,
                CategorySortFilterPrefs(formatFilter = "mp3"),
            ).map { it.identityKey },
        )
    }

    @Test
    fun sortFilterPrefs_persistsIndependentlyPerCategory() {
        val store = InMemoryKvStore()
        val songsPrefs = CategorySortFilterPrefs(
            sortField = LibrarySortField.RECENT_PLAYED,
            ascending = false,
            qualityFilter = LibraryQualityFilter.LOSSLESS,
            formatFilter = "FLAC",
        )
        val foldersPrefs = CategorySortFilterPrefs(
            sortField = LibrarySortField.TITLE,
            ascending = true,
            qualityFilter = LibraryQualityFilter.ALL,
            formatFilter = "",
        )

        LibraryManager.saveCategorySortFilter(store, "songs", songsPrefs)
        LibraryManager.saveCategorySortFilter(store, "folders", foldersPrefs)

        assertEquals(songsPrefs, LibraryManager.loadCategorySortFilter(store, "songs"))
        assertEquals(foldersPrefs, LibraryManager.loadCategorySortFilter(store, "folders"))
        assertEquals(CategorySortFilterPrefs(), LibraryManager.loadCategorySortFilter(store, "albums"))
    }
}
