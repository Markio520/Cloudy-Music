package com.markio520.cloudymusic.data.local

import android.content.Context
import android.content.ContextWrapper
import android.database.sqlite.SQLiteDatabase
import android.database.sqlite.SQLiteException
import com.markio520.cloudymusic.core.CheckedChange
import com.markio520.cloudymusic.core.CloudChange
import com.markio520.cloudymusic.core.CloudDevice
import com.markio520.cloudymusic.core.CloudExtraOrigin
import com.markio520.cloudymusic.core.CloudExtraUploadItem
import com.markio520.cloudymusic.core.CloudExtrasOutcome
import com.markio520.cloudymusic.core.CloudHistoryExtra
import com.markio520.cloudymusic.core.CloudLyricOffsetExtra
import com.markio520.cloudymusic.core.CloudProgressExtra
import com.markio520.cloudymusic.core.CloudQueueExtra
import com.markio520.cloudymusic.core.CloudSong
import com.markio520.cloudymusic.core.CoreResult
import com.markio520.cloudymusic.core.ExchangeOutcome
import com.markio520.cloudymusic.core.OrderExchange
import com.markio520.cloudymusic.core.OrderRecord
import com.markio520.cloudymusic.core.OrderSong
import com.markio520.cloudymusic.core.OrderUpdate
import com.markio520.cloudymusic.data.CloudyRepository
import com.markio520.cloudymusic.data.cloud.CloudLibrary
import com.markio520.cloudymusic.data.cloud.CloudSyncCoordinator
import com.markio520.cloudymusic.data.cloud.CloudSyncScopePrefs
import com.markio520.cloudymusic.data.cloud.CloudSyncFailure
import com.markio520.cloudymusic.data.sameRecording
import com.markio520.cloudymusic.data.cloud.syncPlayback
import com.markio520.cloudymusic.model.ImportPlan
import com.markio520.cloudymusic.model.ImportTrackRecord
import com.markio520.cloudymusic.model.ImportTrackStatus
import com.markio520.cloudymusic.model.PlayMode
import com.markio520.cloudymusic.model.importRecord
import com.markio520.cloudymusic.model.matchedTo
import com.markio520.cloudymusic.model.PlaylistImportRecord
import com.markio520.cloudymusic.model.TrackItem
import com.markio520.cloudymusic.playback.CloudyAutoBrowseTree
import java.io.File
import kotlinx.coroutines.runBlocking
import org.json.JSONArray
import org.json.JSONObject
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.rules.TemporaryFolder

/** Runs the real database code on a real SQLite, see `android.database.sqlite.SqliteHost`. */
class CloudyDatabaseTest {
    @get:Rule
    val temp = TemporaryFolder()

    private val opened = mutableListOf<CloudyDatabase>()
    private val context by lazy {
        object : ContextWrapper(null) {
            override fun getDatabasePath(name: String): File = File(temp.root, name)
            override fun getFilesDir(): File = temp.root
            override fun getApplicationContext(): Context = this
        }
    }

    private fun open() = CloudyDatabase(context).also { opened += it }
    private fun repository() = CloudyRepository(context).also { opened += it.db }

    @After
    fun close() = opened.forEach { it.close() }

    private fun track(id: String) =
        TrackItem(identityKey = id, title = "歌$id", artist = "歌手", uri = "content://media/$id", sourceId = "local")

    private fun record(playlist: String, count: Int) = PlaylistImportRecord(
        playlistId = playlist, sourceName = "来源", format = "csv", importedAt = 1L, totalRawRows = count,
        matchedCount = count, pendingCount = 0, duplicateCount = 0, failedCount = 0,
        items = List(count) {
            ImportTrackRecord(id = "$playlist:$it", rawTitle = "导入的歌曲标题 '$it'?", rawArtist = "歌手",
                status = ImportTrackStatus.MATCHED, matchedIdentityKey = "k$it", locked = it % 2 == 0)
        },
    )

    /** Its import details are not read any more, but the library itself has to open. */
    @Test
    fun lyricLookupCanFinishBeforeTheOnlineQueueWrite() {
        val db = open()
        val song = track("online:1").copy(sourceId = "online", rawSourceJson = "{}")
        db.storeTrackLyrics(song, "[00:01]示例")
        assertEquals("[00:01]示例", db.getTrack(song.identityKey)?.lyricsText)
        db.upsertTracks(listOf(song.copy(lyricsText = "")))
        assertEquals("[00:01]示例", db.getTrack(song.identityKey)?.lyricsText)
        db.storeTrackLyrics(song.copy(title = "过期标题"), "新版本")
        assertEquals(song.title, db.getTrack(song.identityKey)?.title)
        assertEquals("新版本", db.getTrack(song.identityKey)?.lyricsText)
    }

    @Test
    fun aLibraryOfTheFirstVersionStillOpens() {
        val old = SQLiteDatabase(context.getDatabasePath("cloudy_music_library.db"))
        checkNotNull(javaClass.getResource("/library-v1.sql")).readText().split(";\n").filter { it.isNotBlank() }.forEach(old::execSQL)
        old.close()

        val db = open()
        assertEquals(listOf("k0"), db.getPlaylistTracks("p1").map { it.identityKey })
        assertEquals(listOf("k0"), db.getFavoriteTracks().map { it.identityKey })
        assertTrue(db.loadImportRecords().records.isEmpty())
    }

    @Test
    fun aLibraryOfThePreviousVersionOpensAndKeepsItsLists() {
        val old = SQLiteDatabase(context.getDatabasePath("cloudy_music_library.db"))
        checkNotNull(javaClass.getResource("/library-v2.sql")).readText().split(";\n").filter { it.isNotBlank() }.forEach(old::execSQL)
        old.close()

        val db = open()
        assertEquals(setOf("歌单一" to 2, "歌单二" to 1), db.getPlaylists().map { it.name to it.trackCount }.toSet())
        assertEquals(listOf("k0", "k1"), db.getPlaylistTracks("p1").map { it.identityKey })
        assertEquals(listOf("k1", "k0"), db.getFavoriteTracks().map { it.identityKey })
        assertEquals(listOf("k1"), db.getRecentTracks().map { it.identityKey })
        assertEquals("藏起来的歌", db.hiddenTrack("local:ms:9")?.title)
        assertTrue(db.getSourcePacks().isEmpty())
        // Reads by position have to match for a new and an upgraded table.
        db.upsertTracks(listOf(track("new").copy(scanRoot = "root", startMs = 1, endMs = 2, unsupported = true, originSource = "s", originKey = "k")))
        assertEquals(track("new").copy(scanRoot = "root", startMs = 1, endMs = 2, unsupported = true, originSource = "s", originKey = "k",
            addedAt = db.getTrack("new")!!.addedAt), db.getTrack("new"))
        db.setFavorite("new", true)
        assertEquals("new", db.getFavoriteTracks().first().identityKey)
    }

    @Test
    fun versionThreeKeepsListsAndStateAndAddsAlbumTags() {
        val old = open()
        val song = track("local:ms:99").copy(artist = "未知艺术家")
        old.upsertTracks(listOf(song))
        old.setFavorite(song.identityKey, true)
        old.recordRecentPlay(song.identityKey)
        old.putState("last_queue", "keep")
        old.putState("scan_saf:folder", "1000")
        // Only the isolated test database is stripped back to the previous table layout.
        for (column in listOf("disc_number", "track_number", "album_artist", "year", "total_track_count")) {
            old.writableDatabase.execSQL("ALTER TABLE tracks DROP COLUMN $column")
        }
        old.writableDatabase.execSQL("PRAGMA user_version = 3")
        old.close()

        val db = open()
        assertEquals("keep", db.getState("last_queue"))
        assertEquals("0", db.getState("scan_saf:folder"))
        val migrated = song.copy(artist = "未知歌手")
        assertEquals(migrated, db.getFavoriteTracks().single())
        val updated = migrated.copy(discNumber = 2, trackNumber = 7, albumArtist = "群星", year = 2025, totalTrackCount = 12)
        db.upsertTracks(listOf(updated))
        val (recent, at) = db.getRecentTracksWithTimestamps().single()
        assertEquals(updated, recent)
        assertTrue(at > 0L)
        db.removeTracks(listOf(song.identityKey))
        val hidden = requireNotNull(db.hiddenTrack(song.identityKey))
        assertEquals(updated.copy(uri = "", addedAt = hidden.addedAt), hidden)
    }

    @Test
    fun aFailedReadNeverThrowsIntoStartup() {
        val repo = repository()
        assertEquals(emptyMap<String, PlaylistImportRecord>(), repo.loadPlaylistImportRecords()?.records)
        repo.db.writableDatabase.execSQL("DROP TABLE playlist_imports")
        assertNull(repo.loadPlaylistImportRecords())
    }

    @Test
    fun aPlaylistTakesEverythingAlongWhenItsIdChanges() = runBlocking {
        val repo = repository()
        val playlist = repo.createPlaylist("歌单")
        repo.addTracksToPlaylist(playlist.id, listOf(track("a"), track("b")))
        repo.reorderPlaylistTracks(playlist.id, listOf("b", "a"))
        repo.savePlaylistImportRecord(record(playlist.id, 2))
        repo.db.updatePlaylistDetails(playlist.id, "简介", "content://cover", 5L)
        repo.db.blockSync(BlockedSync("add", playlist.id, "s", "k?", "歌", "原因"))
        // Saving the name again must not reset the rest of the row.
        repo.db.upsertPlaylist(playlist.id, "改名")
        repo.db.changePlaylistId(playlist.id, "next")

        val moved = repo.getPlaylists().single()
        assertEquals(listOf("next", "改名", "简介", "content://cover", "content://cover"),
            listOf(moved.id, moved.name, moved.description, moved.customCoverUri, moved.coverUri))
        assertEquals(5L, moved.pinnedAt)
        assertEquals(playlist.createdAt / 60_000, moved.createdAt / 60_000)
        assertEquals(listOf("b", "a"), repo.getPlaylistTracks("next").map { it.identityKey })
        assertEquals(listOf("next:0", "next:1"), repo.loadPlaylistImportRecords()!!.records.getValue("next").items.map { it.id })
        for (table in listOf("playlists", "playlist_tracks", "playlist_imports", "playlist_import_items", "sync_pending_ops", "sync_blocked", "kv_state")) {
            assertTrue(table, repo.db.writableDatabase.run("SELECT * FROM $table").none { playlist.id in it.toString() })
        }
        repo.deletePlaylist("next")
        assertTrue(repo.db.getBlockedSync().isEmpty())
    }

    @Test
    fun favoritesKeepTheirArrangementAndNewOnesGoOnTop() = runBlocking {
        val repo = repository()
        for (id in listOf("a", "b", "c")) repo.toggleFavorite(track(id))
        assertEquals(listOf("c", "b", "a"), repo.getFavoriteTracks().map { it.identityKey })
        repo.removeTracksFromLibrary(listOf("b"))
        repo.db.reorderFavorites(listOf("a", "c"), "op")
        repo.toggleFavorite(track("d"))
        repo.db.upsertTracks(listOf(track("b")))
        assertEquals("d", repo.getFavoriteTracks().first().identityKey)
        assertEquals(listOf("a", "c"), repo.getFavoriteTracks().map { it.identityKey }.filter { it in setOf("a", "c") })
        assertEquals(mapOf("likes" to "op"), repo.db.pendingOrders())
    }

    @Test
    fun theSavedQueueComesBackInOrderAndTheResumeMarkFollowsIt() = runBlocking {
        val repo = repository()
        val songs = List(1200) { track("$it") }
        repo.db.upsertTracks(songs)
        val keys = (songs.map { it.identityKey } + "gone" + "3").toMutableList()
        keys.add(700, "gone")
        repo.savePlaybackSnapshot(keys, 1100, 9L, PlayMode.SHUFFLE)
        val db = repo.db.writableDatabase
        var from = db.statements.size
        val snapshot = repo.loadPlaybackSnapshot()!!
        assertTrue("应成批读取", db.statements.size - from < 10)
        assertEquals(keys - setOf("gone"), snapshot.queue.map { it.identityKey })
        assertEquals("1099", snapshot.queue[snapshot.index].identityKey)
        assertEquals(9L, snapshot.positionMs)

        // Only what follows the first change is written again.
        from = db.statements.size
        repo.savePlaybackSnapshot(keys.dropLast(1), 0, 0L, PlayMode.SHUFFLE)
        assertTrue(db.statements.drop(from).none { it.startsWith("INSERT INTO play_queue") })
        from = db.statements.size
        assertTrue(repo.hasResumableQueue())
        assertEquals("读标记不查库", from, db.statements.size)
        repo.savePlaybackSnapshot(emptyList(), 0, 0L, PlayMode.SHUFFLE)
        assertFalse(repo.hasResumableQueue())
    }

    @Test
    fun songsOfAScannedFolderLeaveWithTheirFiles() = runBlocking {
        val repo = repository()
        fun file(id: String, root: String) = track("local:saf:$id").copy(scanRoot = root)
        repo.db.upsertTracks(listOf(file("1", "A"), file("2", "A"), file("3", "B")))
        repo.toggleFavorite(file("2", "A"))
        assertEquals(1, repo.db.removeScannedTracks("A", keep = setOf("local:saf:1")))
        assertEquals(setOf("local:saf:1", "local:saf:3"), repo.db.getAllTracks().map { it.identityKey }.toSet())
        assertEquals(1, repo.db.removeScannedTracks("A"))
        // The favorite waits for its file, the other song leaves nothing behind.
        assertEquals("歌local:saf:2", repo.db.hiddenTrack("local:saf:2")?.title)
        assertNull(repo.db.hiddenTrack("local:saf:1"))
    }

    @Test
    fun listsAreReadThroughAnIndex() {
        val db = open().writableDatabase
        for (sql in listOf(
            "SELECT * FROM tracks WHERE source_id = 'local' ORDER BY added_at DESC",
            "SELECT * FROM recent_plays ORDER BY played_at DESC LIMIT 60",
            "SELECT * FROM favorites ORDER BY position",
            "SELECT * FROM playlist_tracks WHERE playlist_id = 'p' ORDER BY position",
        )) db.queryPlan(sql).let { plan -> assertTrue(plan, "USING INDEX idx_" in plan && "TEMP B-TREE" !in plan) }
    }

    @Test
    fun aSongOfAnotherDeviceBorrowsTheFileButStaysItself() = runBlocking {
        val repo = repository()
        val foreign = TrackItem(identityKey = "src:11:device-file:h", title = "歌1", artist = "歌手", sourceId = "device-file", sourceKey = "h")
        repo.db.upsertTracks(listOf(foreign, scanned(1)))
        repo.db.linkSong(foreign.identityKey, "local:ms:1")
        val seen = repo.db.getTrack(foreign.identityKey)!!
        assertEquals(scanned(1).uri, seen.uri)
        assertEquals("device-file", seen.sourceId)
        // Saving what is shown does not turn it into a second local file.
        repo.toggleFavorite(seen)
        repo.removeTracksFromLibrary(listOf("local:ms:1"))
        assertFalse(repo.db.getTrack(foreign.identityKey)!!.playable)
        repo.db.replaceMediaStoreTracks(listOf(scanned(1)))
        assertTrue(repo.db.getTrack(foreign.identityKey)!!.playable)
        assertEquals(listOf("local:ms:1"), repo.db.getAllLocalTracks().map { it.identityKey })
    }

    @Test
    fun borrowedFileLinksRejectReusedUrisAndCycles() {
        val db = open()
        val audio = scanned(1).copy(durationMs = 60_000L)
        val foreign = audio.copy(identityKey = "src:11:device-file:a", sourceId = "device-file", sourceKey = "a", uri = "")
        val second = foreign.copy(identityKey = "src:11:device-file:b", sourceKey = "b")
        db.upsertTracks(listOf(audio, foreign, second))
        db.linkSong(foreign.identityKey, audio.identityKey)
        assertEquals(audio.uri, db.getTrack(foreign.identityKey)?.uri)
        for (changed in listOf(audio.copy(title = "不同曲目"), audio.copy(artist = "另一位"), audio.copy(durationMs = 93_000L))) {
            db.upsertTracks(listOf(changed))
            assertFalse(db.getTrack(foreign.identityKey)!!.playable)
        }
        val replacement = audio.copy(identityKey = "local:ms:2", sourceKey = "ms:2", uri = "content://media/2")
        db.upsertTracks(listOf(replacement))
        db.linkForeignSongs()
        assertEquals(replacement.uri, db.getTrack(foreign.identityKey)?.uri)
        db.linkSong(foreign.identityKey, second.identityKey)
        db.linkSong(second.identityKey, foreign.identityKey)
        assertFalse(db.getTrack(foreign.identityKey)!!.playable)
        assertFalse(db.getTrack(second.identityKey)!!.playable)
    }

    @Test
    fun queueAndPositionAreOneReadAndMissingSelectionCannotBeShared() = runBlocking {
        val repo = repository()
        val items = listOf(track("a"), track("b"))
        repo.db.upsertTracks(items)
        repo.savePlaybackSnapshot(listOf("a", "gone", "b"), 1, 15_000L, PlayMode.REPEAT_ALL)
        val database = repo.db.writableDatabase
        val offset = database.statements.size
        val local = repo.loadPlaybackSnapshot()!!
        val reads = database.statements.drop(offset)
        assertEquals("BEGIN", reads.first())
        assertEquals("COMMIT", reads.last())
        assertEquals("b", local.queue[local.index].identityKey)
        assertEquals(0L, local.positionMs)
        assertNull(repo.loadPlaybackSnapshot(requireSavedSelection = true))
        repo.savePlaybackSnapshot(null, 2, 0L, PlayMode.REPEAT_ALL)
        val shared = repo.loadPlaybackSnapshot(requireSavedSelection = true)!!
        assertEquals(1, shared.index)
        assertEquals(0L, shared.positionMs)
    }

    @Test
    fun newLibraryStoresImportsPerSongAndRemovesThemWithThePlaylist() = runBlocking {
        val repo = repository()
        val playlist = repo.createPlaylist("歌单")
        repo.savePlaylistImportRecord(record(playlist.id, 3))
        repo.savePlaylistImportRecord(record(playlist.id, 2))
        assertEquals(record(playlist.id, 2), repo.loadPlaylistImportRecords()?.records?.get(playlist.id))
        repo.deletePlaylist(playlist.id)
        assertTrue(repo.loadPlaylistImportRecords()!!.records.isEmpty())
        val rows = repo.db.readableDatabase.rawQuery("SELECT COUNT(*) AS n FROM playlist_import_items", null)
        rows.moveToFirst()
        assertEquals(0, rows.getInt(0))
    }

    @Test
    fun longSettingsComeBackWhole() {
        val db = open()
        val text = "歌'?\n".repeat(700_000)
        db.putState("long", text)
        val from = db.writableDatabase.statements.size
        assertEquals(text, db.getState("long"))
        // All pieces come from one transaction: a write in between cannot mix two values.
        val reads = db.writableDatabase.statements.drop(from).drop(1)
        assertEquals("BEGIN" to "COMMIT", reads.first() to reads.last())
        assertTrue(reads.count { "substr" in it } > 1)
        assertEquals("x", db.getState("missing", "x"))
        db.putState("empty", "")
        assertEquals("", db.getState("empty", "x"))
    }

    @Test
    fun appendingManySongsLooksUpTheEndOnceAndMembershipUsesAnIndex() = runBlocking {
        val repo = repository()
        val db = repo.db.writableDatabase
        val playlist = repo.createPlaylist("歌单")
        val from = db.statements.size
        repo.addTracksToPlaylist(playlist.id, List(200) { track("$it") })
        assertEquals(1, db.statements.drop(from).count { "MAX(position)" in it })
        assertEquals(1, db.statements.drop(from).count { it.startsWith("SELECT identity_key FROM playlist_tracks") })
        assertEquals(List(200) { "$it" }, repo.getPlaylistTracks(playlist.id).map { it.identityKey })
        val plan = db.queryPlan("SELECT playlist_id FROM playlist_tracks WHERE identity_key = '1'")
        assertTrue(plan, "idx_playlist_tracks_identity" in plan)
        assertEquals(setOf(playlist.id), repo.db.playlistsContaining("7"))
    }

    @Test
    fun removingFromTheLibraryKeepsFavoritesPlaylistsAndRecents() = runBlocking {
        val repo = repository()
        val songs = listOf(track("a"), track("b"), track("c"))
        val playlist = repo.createPlaylist("歌单")
        repo.addTracksToPlaylist(playlist.id, songs)
        repo.toggleFavorite(songs[1])
        repo.recordRecentPlay("b")
        val pending = repo.db.getPendingSyncOps().size

        assertEquals(1, repo.removeTracksFromLibrary(listOf("b")))
        assertEquals(listOf("a", "c"), repo.getPlaylistTracks(playlist.id).map { it.identityKey })
        assertTrue(repo.db.getFavoriteKeys().isEmpty())
        assertTrue(repo.db.getRecentTracks().isEmpty())
        assertEquals("移除曲目不改用户的列表，不应产生同步记录", pending, repo.db.getPendingSyncOps().size)

        // The next scan finds the file again.
        repo.db.replaceMediaStoreTracks(listOf(track("b")))
        repo.db.upsertTracks(listOf(track("b")))
        assertEquals(listOf("a", "b", "c"), repo.getPlaylistTracks(playlist.id).map { it.identityKey })
        assertEquals(setOf("b"), repo.db.getFavoriteKeys())
        assertEquals(listOf("b"), repo.db.getRecentTracks().map { it.identityKey })
    }

    private fun scanned(id: Int) = TrackItem(identityKey = "local:ms:$id", title = "歌$id", artist = "歌手",
        uri = "content://media/external/audio/media/$id", sourceKey = "ms:$id")

    @Test
    fun movedRecordingRetainsLibraryIdentityAndLyricChoicesAcrossRepeatedScans() {
        val repo = repository()
        val db = repo.db
        val old = scanned(1).copy(durationMs = 181234, addedAt = 42, lyricsText = "绑定的歌词")
        val key = old.identityKey
        val next = scanned(2).copy(title = "  歌1 ", durationMs = old.durationMs, lyricsText = "新旁挂")
        db.upsertTracks(listOf(old))
        db.setFavorite(key, true)
        db.upsertPlaylist("p", "歌单")
        db.addTrackToPlaylist("p", key)
        db.recordRecentPlay(key)
        db.savePlaybackSnapshot(listOf(key), 0, 321L, PlayMode.SEQUENTIAL)
        repo.saveLyricsPrefs(repo.loadLyricsPrefs().bindLocalLyrics(key, "content://lyrics/1"))
        repo.setPickedLyrics(key, "手选歌词")
        repeat(2) {
            db.replaceMediaStoreTracks(listOf(next), incremental = true)
            val row = db.getAllLocalTracks().single()
            assertEquals(key, row.identityKey)
            assertEquals(old.sourceKey, row.sourceKey)
            assertEquals(next.uri, row.uri)
            assertEquals(42L, row.addedAt)
            assertEquals("", row.lyricsText)
            assertEquals(old.lyricsText, db.getTrack(key)!!.lyricsText)
            assertEquals(row, db.getFavoriteTracks().single())
            assertEquals(row, db.getPlaylistTracks("p").single())
            assertEquals(row, db.getRecentTracks().single())
            assertEquals(listOf(key), db.queueKeys())
            assertTrue(db.hasResumableQueue())
            assertEquals("content://lyrics/1", repo.loadLyricsPrefs().boundLocalLyricsUri[key])
            assertEquals("手选歌词", repo.pickedLyrics(key))
            assertNull(db.hiddenTrack(key))
        }
    }

    @Test
    fun laterScanRecoversHistoryOnlyAndLyricsOnlySongsWithNoFavoriteOrPlaylist() {
        val repo = repository()
        val db = repo.db
        val old = (1..3).map { scanned(it).copy(durationMs = 80001L) }
        db.upsertTracks(old)
        db.recordRecentPlay(old[0].identityKey)
        repo.setPickedLyrics(old[1].identityKey, "手选")
        repo.saveLyricsPrefs(repo.loadLyricsPrefs().bindLocalLyrics(old[2].identityKey, "content://lyrics/3"))
        db.replaceMediaStoreTracks(emptyList())
        assertTrue(db.getAllLocalTracks().isEmpty())
        val next = old.mapIndexed { i, song -> scanned(11 + i).copy(title = song.title, durationMs = song.durationMs) }
        db.replaceMediaStoreTracks(next)
        assertEquals(next.map { it.uri }, db.getTracks(old.map { it.identityKey }).map { it.uri })
    }

    @Test
    fun manualRemovalFilteringAmbiguityAndConflictingEvidenceNeverStealANewFile() {
        val db = open()
        val old = (1..8).map { scanned(it).copy(durationMs = 187001, album = "专辑", coverUri = "cover;v=1.2.54321") }
        db.upsertTracks(old)
        old.forEach { db.setFavorite(it.identityKey, true) }
        db.removeTracks(listOf(old[0].identityKey))
        val next = old.mapIndexed { index, song ->
            scanned(101 + index).copy(
                title = song.title, album = if (index == 2) "其他专辑" else song.album,
                durationMs = if (index == 3) 187002 else song.durationMs,
                coverUri = if (index == 4) "cover;v=5.8.99999" else song.coverUri,
                artist = if (index == 5) "其他歌手" else song.artist,
            )
        } + scanned(201).copy(title = old[6].title, durationMs = 187001)
        db.upsertTracks(listOf(next[7])) // An existing copy is not a newly relocated recording.
        db.replaceMediaStoreTracks(next, filteredUris = setOf(old[1].uri))
        assertTrue(db.getFavoriteTracks().isEmpty())
        assertEquals(next.map { it.identityKey }.toSet(), db.getAllLocalTracks().map { it.identityKey }.toSet())
    }

    @Test
    fun safMoveWaitsForTheFullFolderScanAndCanUseSizeWhenDurationIsMissing() {
        val db = open()
        val old = track("local:saf:a").copy(scanRoot = "A", coverUri = "cover;v=10.65536.none")
        val moved = old.copy(identityKey = "local:saf:b", uri = "content://tree/B", scanRoot = "B", coverUri = "cover;v=11.65536.none")
        db.upsertTracks(listOf(old))
        db.setFavorite(old.identityKey, true)
        db.importSafTracks(listOf(moved), rescan = true)
        db.removeScannedTracks("A", keep = emptySet())
        assertTrue(db.getFavoriteTracks().isEmpty())
        val remap = db.linkForeignSongs(listOf(old), listOf(moved))
        assertEquals(mapOf(moved.identityKey to old.identityKey), remap)
        assertEquals(moved.uri, db.getFavoriteTracks().single().uri)
        assertEquals("B", db.getAllLocalTracks().single().scanRoot)
    }

    private fun CloudyRepository.receive(kind: String, list: String, song: CloudSong) {
        val keys = db.alternateTrackKeys()
        applyRemoteChange(CloudChange("remote-$kind", kind, list, song = song)) { source, key -> keys[source to key] }
    }

    @Test
    fun changesFromOtherDevicesReachSongsRemovedFromTheLibrary() = runBlocking {
        for (recorded in listOf(true, false)) {
            val repo = repository()
            val songs = listOf(scanned(1), scanned(2), scanned(3))
            val playlist = repo.createPlaylist("歌单")
            repo.addTracksToPlaylist(playlist.id, songs)
            repo.toggleFavorite(songs[0])
            repo.toggleFavorite(songs[2])
            repo.removeTracksFromLibrary(songs.map { it.identityKey })
            // Songs hidden by the previous version have no record.
            if (!recorded) repo.db.writableDatabase.execSQL("DELETE FROM hidden_tracks")

            repo.receive("remove", "likes", CloudSong("local", "ms:1", "歌1", "歌手", "", 0))
            repo.receive("remove", playlist.id, CloudSong("local", "ms:2", "歌2", "歌手", "", 0))
            // This device's own like coming back must not create a second song.
            repo.receive("add", "likes", CloudSong("local", "ms:3", "歌3", "歌手", "", 0))
            assertTrue(repo.db.getAllTracks().isEmpty())

            repo.db.replaceMediaStoreTracks(songs)
            assertEquals(setOf("local:ms:3"), repo.db.getFavoriteKeys())
            assertEquals(listOf("local:ms:1", "local:ms:3"), repo.getPlaylistTracks(playlist.id).map { it.identityKey })
            assertEquals(3, repo.db.getAllTracks().size)
            repo.db.writableDatabase.execSQL("DELETE FROM tracks")
            repo.db.writableDatabase.execSQL("DELETE FROM favorites")
        }
    }

    @Test
    fun aHiddenSongAddedElsewhereShowsUpOnceAndGetsItsFileBack() = runBlocking {
        val repo = repository()
        val song = scanned(1)
        val playlist = repo.createPlaylist("歌单")
        repo.db.upsertTracks(listOf(song))
        repo.toggleFavorite(song)
        repo.removeTracksFromLibrary(listOf(song.identityKey))
        repo.receive("add", playlist.id, CloudSong("local", "ms:1", "歌1", "歌手", "", 0))
        assertEquals(listOf("local:ms:1" to false), repo.getPlaylistTracks(playlist.id).map { it.identityKey to it.playable })
        repo.db.replaceMediaStoreTracks(listOf(song))
        assertEquals(listOf("local:ms:1" to true), repo.getPlaylistTracks(playlist.id).map { it.identityKey to it.playable })
        assertEquals(1, repo.db.getAllTracks().size)
    }

    @Test
    fun aDownloadRemovedFromTheLibraryComesBackAsTheSameSong() = runBlocking {
        val repo = repository()
        val file = temp.newFile("私有 目录.flac")
        fun download(id: String, uri: String) = TrackItem(identityKey = "local:dl:$id", title = "下载$id", artist = "歌手", uri = uri,
            sourceKey = "dl:src:$id", format = "FLAC", lyricsText = "[00:01.00]词", addedAt = 5L)
        val songs = listOf(download("a", "content://media/external/audio/media/9"), download("b", file.toURI().toString()),
            download("c", "content://media/external/audio/media/10"))
        val playlist = repo.createPlaylist("歌单")
        repo.addTracksToPlaylist(playlist.id, songs)
        repo.toggleFavorite(songs[0])
        repo.removeTracksFromLibrary(songs.map { it.identityKey })
        assertTrue(repo.getPlaylistTracks(playlist.id).isEmpty())

        // Picking one unrelated file does not bring removed songs back.
        repo.db.importSafTracks(listOf(TrackItem(identityKey = "local:saf:other", title = "其他", artist = "歌手",
            uri = "content://docs/other", sourceKey = "saf:other")))
        assertEquals(1, repo.db.getAllTracks().size)
        repo.removeTracksFromLibrary(listOf("local:saf:other"))

        // The file of "c" was deleted. The other two are still there, one of them invisible to the system scan.
        repo.db.replaceMediaStoreTracks(listOf(scanned(9)))
        assertEquals(songs.take(2).map { it.copy(lyricsText = "") }, repo.getPlaylistTracks(playlist.id))
        for (s in songs.take(2)) assertEquals(s.lyricsText, repo.db.getTrack(s.identityKey)!!.lyricsText)
        assertEquals(setOf("local:dl:a"), repo.db.getFavoriteKeys())
        assertEquals(2, repo.db.getAllTracks().size)
    }

    @Test
    fun reorderingKeepsHiddenSongsInPlaceAndInTheUploadedOrder() = runBlocking {
        val repo = repository()
        val songs = List(4) { scanned(it) }
        val playlist = repo.createPlaylist("歌单")
        repo.addTracksToPlaylist(playlist.id, songs)
        repo.removeTracksFromLibrary(listOf("local:ms:2"))
        repo.reorderPlaylistTracks(playlist.id, listOf("local:ms:3", "local:ms:1", "local:ms:0"))
        val expected = listOf(3, 1, 2, 0)
        assertEquals(expected.map { "ms:$it" }, repo.db.getPlaylistLinks(playlist.id).map { it.sourceKey })

        var sent = emptyList<OrderUpdate>()
        val result = repo.syncLibrary(device, CloudSyncScopePrefs(), { _, after, _ -> CoreResult(true, ExchangeOutcome(after, emptyList())) },
            { _, after, updates -> if (updates.isNotEmpty()) sent = updates; CoreResult(true, OrderExchange(true, after, emptyList())) }, check = ::allFine) { _, _ -> true }
        assertTrue(result.ok)
        assertEquals(expected.map { OrderSong("local", "ms:$it") }, sent.single().songs)
        repo.db.upsertTracks(songs)
        assertEquals(expected.map { "local:ms:$it" }, repo.getPlaylistTracks(playlist.id).map { it.identityKey })
    }

    @Test
    fun reimportAlsoDropsOldImportedSongsThatAreHidden() = runBlocking {
        val repo = repository()
        val old = ImportPlan(List(3) { scanned(it) }, 0, 0)
        val playlist = repo.commitPlaylistImport("歌单", old) { record(it.id, 0).copy(items = old.tracks.map { t -> item(t) }) }
        val before = repo.loadPlaylistImportRecords()!!.records.getValue(playlist.id)
        repo.removeTracksFromLibrary(listOf("local:ms:1"))
        val plan = ImportPlan(listOf(scanned(0), scanned(5)), 0, 0)
        repo.reimportPlaylist(before, plan, before.copy(items = plan.tracks.map(::item)))
        repo.db.upsertTracks(old.tracks)
        assertEquals(listOf("local:ms:0", "local:ms:5"), repo.getPlaylistTracks(playlist.id).map { it.identityKey })
    }

    private suspend fun allFine(ops: List<CloudChange>) = CoreResult(true, ops.map { CheckedChange(it) })
    @Test
    fun newImportMatchesTakeThePlaceOfTheirPlaceholders() = runBlocking {
        val repo = repository()
        val pending = List(2) { TrackItem("import:$it", "缺$it", "歌手", sourceId = "import", sourceKey = "imp-$it") }
        val plan = ImportPlan(listOf(pending[0], scanned(1), pending[1]), 0, 0)
        val playlist = repo.commitPlaylistImport("歌单", plan) { plan.importRecord(it.id, null, it.name, 1L) }
        val before = repo.loadPlaylistImportRecords()!!.records.getValue(playlist.id)
        val next = before.copy(items = before.items.map { if (it.rawTitle == "缺0") it.matchedTo(scanned(7)) else it })
        repo.replaceImportedSongs(next, listOf("import:0" to scanned(7)))
        assertEquals(listOf("local:ms:7", "local:ms:1", "import:1"), repo.getPlaylistTracks(playlist.id).map { it.identityKey })
        assertEquals(next, repo.loadPlaylistImportRecords()!!.records.getValue(playlist.id))
    }

    @Test
    fun aSongTakenOutOfAnImportedPlaylistStaysOutOnReimport() = runBlocking {
        val repo = repository()
        val plan = ImportPlan(List(3) { scanned(it) }, 0, 0)
        val playlist = repo.commitPlaylistImport("歌单", plan) { plan.importRecord(it.id, null, it.name, 1L) }
        val before = repo.loadPlaylistImportRecords()!!.records.getValue(playlist.id)
        repo.removeTrackFromPlaylist(playlist.id, scanned(1))
        val done = repo.reimportPlaylist(before, plan, plan.importRecord(playlist.id, null, "歌单", 2L, before))
        assertEquals(1, done.skipped)
        assertEquals(listOf("local:ms:0", "local:ms:2"), repo.getPlaylistTracks(playlist.id).map { it.identityKey })
        assertEquals(3, done.record.items.size)
    }

    private val device = CloudDevice(base = "https://cloud.invalid", token = "t", library = "l")

    @Test
    fun fullCloudStorageStillReceivesAndUploadsLater() = runBlocking {
        val repo = repository()
        val mine = scanned(1)
        val playlist = repo.createPlaylist("本机歌单")
        repo.addTracksToPlaylist(playlist.id, listOf(mine, scanned(2)))
        repo.reorderPlaylistTracks(playlist.id, listOf("local:ms:2", "local:ms:1"))
        val waiting = repo.db.getPendingSyncOps()
        val remote = CloudChange("r1", "add", "likes", song = CloudSong("other", "x", "别的设备加的歌", "歌手", "", 0))
        val prefs = CloudSyncScopePrefs()

        var full = true
        val uploads = mutableListOf<Int>()
        val exchange: suspend (CloudDevice, Long, List<CloudChange>) -> CoreResult<ExchangeOutcome> = { _, after, changes ->
            uploads += changes.size
            when {
                full && changes.isNotEmpty() -> CoreResult(false, error = "满", code = "storage_full")
                // The first waiting edit had reached the cloud before, only its reply was lost.
                after == 0L -> CoreResult(true, ExchangeOutcome(2L, listOf(remote, waiting.first())))
                else -> CoreResult(true, ExchangeOutcome(after + changes.size, changes))
            }
        }
        val orders = mutableListOf<Int>()
        val exchangeOrder: suspend (CloudDevice, Long, List<OrderUpdate>) -> CoreResult<OrderExchange> = { _, after, updates ->
            orders += updates.size
            if (full && updates.isNotEmpty()) CoreResult(false, error = "满", code = "storage_full")
            else CoreResult(true, OrderExchange(true, after + updates.size, updates.map { OrderRecord(it.list, it.songs) }))
        }

        val refused = repo.syncLibrary(device, prefs, exchange, exchangeOrder, check = ::allFine) { _, _ -> true }
        assertFalse(refused.ok)
        assertEquals("storage_full", refused.code)
        // The edit of this phone that came back is not something received.
        assertEquals(1, refused.data?.pulled)
        assertEquals(setOf("别的设备加的歌"), repo.db.getFavoriteTracks().map { it.title }.toSet())
        assertEquals(waiting.drop(1).map { it.id }, repo.db.getPendingSyncOps().map { it.id })
        assertEquals(setOf(playlist.id), repo.db.pendingOrders().keys)
        assertEquals(listOf(3, 0, 0), uploads)
        assertEquals(listOf(0), orders)

        full = false
        val done = repo.syncLibrary(device, prefs, exchange, exchangeOrder, check = ::allFine) { _, _ -> true }
        assertTrue(done.ok)
        assertTrue(repo.db.getPendingSyncOps().isEmpty())
        assertTrue(repo.db.pendingOrders().isEmpty())
        assertEquals(listOf("local:ms:2", "local:ms:1"), repo.getPlaylistTracks(playlist.id).map { it.identityKey })
    }

    /** A cloud that keeps the whole history and can be put back to an older backup. */
    private class RestorableCloud {
        val history = mutableListOf<CloudChange>()
        private val orders = mutableListOf<OrderRecord>()
        private var lost = 0L
        var failAfter = Int.MAX_VALUE

        fun goBack(size: Int) {
            lost = history.size.toLong()
            while (history.size > size) history.removeAt(history.lastIndex)
            orders.clear()
        }

        val exchange: suspend (CloudDevice, Long, List<CloudChange>) -> CoreResult<ExchangeOutcome> = { _, after, changes ->
            when {
                failAfter-- <= 0 -> CoreResult(false, error = "网络中断", code = "network")
                after > history.size || after in (history.size + 1)..lost ->
                    CoreResult(false, error = "云端同步版本早于本机", code = "cursor_rollback")
                else -> {
                    changes.filter { new -> history.none { it.id == new.id } }.forEach(history::add)
                    val page = history.drop(after.toInt()).take(3)
                    CoreResult(true, ExchangeOutcome(after + page.size, page))
                }
            }
        }
        val exchangeOrder: suspend (CloudDevice, Long, List<OrderUpdate>) -> CoreResult<OrderExchange> = { _, after, updates ->
            if (after > orders.size) CoreResult(false, error = "云端同步版本早于本机", code = "cursor_rollback")
            else {
                updates.forEach { orders += OrderRecord(it.list, it.songs) }
                CoreResult(true, OrderExchange(true, orders.size.toLong(), orders.drop(after.toInt())))
            }
        }

        fun playlist(name: String) = CloudLibrary().also { history.forEach(it::apply) }.let { cloud ->
            cloud.playlists.filterValues { it == name }.keys.map { id -> cloud.songs(id).map { it.key } }
        }
        fun likes() = CloudLibrary().also { history.forEach(it::apply) }.songs("likes").map { it.key }.toSet()
    }

    private suspend fun CloudyRepository.sync(cloud: RestorableCloud, prefs: CloudSyncScopePrefs = CloudSyncScopePrefs()) =
        syncLibrary(device, prefs, cloud.exchange, cloud.exchangeOrder, check = ::allFine) { _, _ -> true }

    private fun remoteSong(key: String) = CloudSong("demo", key, key, "歌手", "", 0)
    private fun CloudyRepository.songsOf(name: String) =
        db.getPlaylists().single { it.name == name }.let { db.getPlaylistTracks(it.id) }.map { it.sourceKey }
    private fun CloudyRepository.likedKeys() = db.getFavoriteTracks().map { it.sourceKey }.toSet()

    @Test
    fun startingOverMergesBothSidesAfterTheCloudWentBack() = runBlocking {
        val repo = repository()
        val cloud = RestorableCloud()
        val kept = repo.createPlaylist("旧名")
        repo.addTracksToPlaylist(kept.id, listOf(online("a"), online("b")))
        repo.toggleFavorite(online("before"))
        repo.toggleFavorite(online("undone"))
        repo.toggleFavorite(online("undone"))
        repo.toggleFavorite(online("undone"))
        assertTrue(repo.sync(cloud).ok)
        val backup = cloud.history.size

        repo.toggleFavorite(online("after"))
        repo.addTracksToPlaylist(kept.id, listOf(online("c")))
        repo.reorderPlaylistTracks(kept.id, listOf("c", "a", "b").map { online(it).identityKey })
        repo.renamePlaylist(kept.id, "新名")
        val later = repo.createPlaylist("后建")
        repo.addTracksToPlaylist(later.id, listOf(online("x"), online("y")))
        assertTrue(repo.sync(cloud).ok)

        cloud.goBack(backup)
        cloud.history += CloudChange("r1", "add", "likes", song = remoteSong("cloud"))
        cloud.history += CloudChange("r2", "create", "elsewhere", "云端新歌单")
        cloud.history += CloudChange("r3", "add", "elsewhere", song = remoteSong("e"))
        cloud.history += CloudChange("r4", "add", kept.id, song = remoteSong("d"))
        // Removed here while the sync was stopped.
        repo.toggleFavorite(online("before"))
        assertEquals("cursor_rollback", repo.sync(cloud).code)
        assertEquals("cursor_rollback", repo.sync(cloud).code)
        val before = cloud.history.size

        repo.cloud.requestRejoin()
        assertTrue(repo.sync(cloud).ok)
        assertEquals(setOf("undone", "after", "cloud"), repo.likedKeys())
        assertEquals(listOf("c", "a", "b", "d"), repo.songsOf("新名"))
        assertEquals(listOf("x", "y"), repo.songsOf("后建"))
        assertEquals(listOf("e"), repo.songsOf("云端新歌单"))
        assertEquals(repo.likedKeys(), cloud.likes())
        assertEquals(listOf(setOf("a", "b", "c", "d")), cloud.playlist("新名").map { it.toSet() })
        assertEquals(listOf(listOf("x", "y")), cloud.playlist("后建"))
        // Only what the cloud was missing goes up.
        assertEquals(mapOf("remove" to 1, "add" to 4, "create" to 1, "rename" to 1),
            cloud.history.drop(before).groupingBy { it.kind }.eachCount())

        val total = cloud.history.size
        assertTrue(repo.sync(cloud).ok)
        assertEquals(total, cloud.history.size)
        assertTrue(repo.db.getPendingSyncOps().isEmpty())
        repo.toggleFavorite(online("after"))
        assertTrue(repo.sync(cloud).ok)
        assertEquals(setOf("undone", "cloud"), cloud.likes())
    }

    @Test
    fun startingOverGoesOnAfterALostConnection() = runBlocking {
        val repo = repository()
        val cloud = RestorableCloud()
        assertTrue(repo.sync(cloud).ok)
        val list = repo.createPlaylist("歌单")
        repo.addTracksToPlaylist(list.id, List(8) { online("s$it") })
        repo.toggleFavorite(online("liked"))
        assertTrue(repo.sync(cloud).ok)
        cloud.goBack(0)
        repeat(5) { cloud.history += CloudChange("r$it", "add", "likes", song = remoteSong("r$it")) }
        repo.cloud.requestRejoin()
        var failures = 0
        for (calls in 0..20) {
            cloud.failAfter = calls
            if (repo.sync(cloud).ok) break
            failures++
            assertEquals(8, repo.songsOf("歌单").size)
            assertTrue("liked" in repo.likedKeys())
        }
        assertTrue(failures > 2)
        assertEquals(List(8) { "s$it" }, repo.songsOf("歌单"))
        assertEquals(listOf(8), cloud.playlist("歌单").map { it.size })
        assertEquals(List(5) { "r$it" }.toSet() + "liked", cloud.likes())
        assertEquals(cloud.likes(), repo.likedKeys())
        assertEquals(cloud.history.size, cloud.history.distinctBy { Triple(it.kind, it.list, it.song?.key) }.size)
    }

    @Test
    fun aPausedKindStartsOverWhenItIsTurnedOnAgain() = runBlocking {
        val repo = repository()
        val cloud = RestorableCloud()
        val list = repo.createPlaylist("歌单")
        repo.addTracksToPlaylist(list.id, listOf(online("a"), online("b")))
        // Removed and added again: replaying this history must not take the song away.
        repo.removeTracksFromPlaylist(list.id, listOf(online("a")))
        assertTrue(repo.sync(cloud).ok)
        val backup = cloud.history.size
        repo.addTracksToPlaylist(list.id, listOf(online("a")))
        repo.toggleFavorite(online("liked"))
        assertTrue(repo.sync(cloud).ok)
        cloud.goBack(backup)
        cloud.history += CloudChange("r1", "add", list.id, song = remoteSong("cloud"))

        val likesOnly = CloudSyncScopePrefs(syncPlaylists = false)
        repo.cloud.requestRejoin()
        assertTrue(repo.sync(cloud, likesOnly).ok)
        assertEquals(setOf("liked"), cloud.likes())
        assertEquals(listOf("b", "a"), repo.songsOf("歌单"))
        assertEquals(listOf(listOf("b", "cloud")), cloud.playlist("歌单"))

        assertTrue(repo.sync(cloud).ok)
        assertEquals(setOf("a", "b", "cloud"), repo.songsOf("歌单").toSet())
        assertEquals(listOf(setOf("a", "b", "cloud")), cloud.playlist("歌单").map { it.toSet() })
        val total = cloud.history.size
        assertTrue(repo.sync(cloud).ok)
        assertEquals(total, cloud.history.size)
    }

    @Test
    fun aPlaylistDeletedInTheCloudGoesUpAgainWithItsImportDetails() = runBlocking {
        val repo = repository()
        val cloud = RestorableCloud()
        val plan = ImportPlan(listOf(online("a"), online("b")), 0, 0)
        val list = repo.commitPlaylistImport("导入", plan) { record(it.id, 0).copy(items = plan.tracks.map(::item)) }
        val dropped = repo.createPlaylist("本机删掉的")
        assertTrue(repo.sync(cloud).ok)
        val backup = cloud.history.size
        repo.toggleFavorite(online("liked"))
        assertTrue(repo.sync(cloud).ok)
        cloud.goBack(backup)
        cloud.history += CloudChange("r1", "delete", list.id)
        repo.deletePlaylist(dropped.id)

        repo.cloud.requestRejoin()
        assertTrue(repo.sync(cloud).ok)
        assertTrue(repo.sync(cloud).ok)
        val now = repo.db.getPlaylists().single()
        assertEquals("导入", now.name)
        assertEquals(listOf("a", "b"), repo.songsOf("导入"))
        assertEquals(setOf(now.id), repo.loadPlaylistImportRecords()!!.records.keys)
        assertEquals(2, repo.loadPlaylistImportRecords()!!.records.getValue(now.id).items.size)
        assertEquals(listOf(listOf("a", "b")), cloud.playlist("导入"))
        assertTrue(cloud.playlist("本机删掉的").isEmpty())
    }

    @Test
    fun aFailedMergeChangesNothing() = runBlocking {
        val repo = repository()
        val cloud = RestorableCloud()
        repo.toggleFavorite(online("mine"))
        cloud.history += CloudChange("r1", "add", "likes", song = remoteSong("cloud"))
        repo.cloud.requestRejoin()
        val waiting = repo.db.getPendingSyncOps()
        failOnWrite(repo.db, 1, "sync_cursor")
        assertTrue(runCatching { repo.sync(cloud) }.isFailure)
        repo.db.writableDatabase.beforeWrite = null
        assertEquals(setOf("mine"), repo.likedKeys())
        assertEquals(waiting, repo.db.getPendingSyncOps())
        assertTrue(repo.sync(cloud).ok)
        assertEquals(setOf("mine", "cloud"), cloud.likes())
    }

    /** Keeps one item of each kind like the server: an upload that does not know the newest one is skipped. */
    private class PlaybackCloud {
        /** What the server had seen before it was put back from a backup. */
        var lost = 0L

        fun goBack() = JSONObject(items.mapValues { it.value.second }).toString().let { saved ->
            { lost = version; items.clear(); version = 0L; JSONObject(saved).let { o -> o.keys().forEach { put(it, o.getJSONObject(it)) } } }
        }

        private val items = linkedMapOf<String, Pair<Long, JSONObject>>()
        var version = 0L

        /** When the server took each item and whether this phone had sent it. */
        private val origins = hashMapOf<String, Pair<Long, Boolean>>()

        fun put(kind: String, payload: JSONObject, own: Boolean = false, ageSeconds: Long = 0) {
            items[kind] = ++version to payload
            origins[kind] = System.currentTimeMillis() - ageSeconds * 1000 to own
        }
        fun payload(kind: String) = items.getValue(kind).second
        fun offsets() = payload("lyric_offset").getJSONObject("offsets").let { o -> o.keys().asSequence().associateWith { o.getInt(it) } }

        fun exchange(after: Long, uploads: List<CloudExtraUploadItem>): CoreResult<CloudExtrasOutcome> {
            if (after > version && after <= lost) return CoreResult(false, error = "云端同步版本早于本机", code = "cursor_rollback")
            for (item in uploads) {
                val payload = JSONObject(item.payloadJson)
                val old = items[item.kind]
                val empty = item.kind == "lyric_offset" && payload.getJSONObject("offsets").length() == 0
                if (old != null && (after < old.first || empty && !item.clear)) continue
                put(item.kind, payload, own = true)
            }
            fun news(kind: String) = items[kind]?.takeIf { it.first > after }?.second
            fun song(o: JSONObject) = CloudSong(o.getString("source"), o.getString("key"), o.optString("title"),
                o.optString("artist"), o.optString("album"), o.optLong("duration"))
            fun songs(o: JSONObject) = o.getJSONArray("songs").let { list -> List(list.length()) { song(list.getJSONObject(it)) } }
            return CoreResult(true, CloudExtrasOutcome(
                supported = true,
                after = maxOf(after, version),
                history = news("history")?.let { CloudHistoryExtra(songs(it), it.getLong("updatedAt")) },
                progress = news("progress")?.let {
                    CloudProgressExtra(song(it.getJSONObject("song")), it.getLong("positionMs"), it.getLong("updatedAt"), it.optString("deviceName"))
                },
                queue = news("queue")?.let {
                    CloudQueueExtra(songs(it), it.getInt("index"), it.getLong("positionMs"), it.getLong("updatedAt"))
                },
                lyricOffset = if (news("lyric_offset") == null) null else CloudLyricOffsetExtra(offsets(), 0L),
                origin = origins.mapValues { (_, o) -> CloudExtraOrigin((System.currentTimeMillis() - o.first) / 1000, o.second) },
            ))
        }
    }

    private suspend fun CloudyRepository.syncPlayback(server: PlaybackCloud, prefs: CloudSyncScopePrefs) =
        cloud.syncPlayback(this, device, prefs, connected = { true }, check = ::allFine) { after, items -> server.exchange(after, items) }

    private fun offsets(vararg pairs: Pair<String, Int>) = JSONObject().put("updatedAt", 1L)
        .put("offsets", JSONObject(pairs.associate { "demo\u0000${it.first}" to it.second }))

    private fun online(key: String) = TrackItem(identityKey = "src:4:demo:$key", title = key, artist = "歌手",
        durationMs = 1000, sourceId = "demo", sourceKey = key)

    @Test
    fun lyricOffsetsOfOtherDevicesArriveAndAreNeverDropped() = runBlocking {
        val repo = repository()
        val server = PlaybackCloud()
        val prefs = CloudSyncScopePrefs(syncLyricOffsets = true)
        fun adjust(key: String, by: Long) = repo.saveLyricsPrefs(repo.loadLyricsPrefs().adjustOffset("src:4:demo:$key", by))
        fun here(key: String) = repo.loadLyricsPrefs().offsetFor("src:4:demo:$key")
        fun cloud() = server.offsets().mapKeys { it.key.substringAfter('\u0000') }
        repo.db.upsertTracks(listOf(online("a"), online("b")))
        adjust("a", 500)
        adjust("b", 500)
        server.put("lyric_offset", offsets("a" to 100, "elsewhere" to 300))

        // First contact: the cloud's value for the same song, everything else from both.
        repo.syncPlayback(server, prefs)
        assertEquals(100L, here("a"))
        assertEquals(mapOf("a" to 100, "b" to 500, "elsewhere" to 300), cloud())

        adjust("b", 500)
        repo.syncPlayback(server, prefs)
        assertEquals(mapOf("a" to 100, "b" to 1000, "elsewhere" to 300), cloud())

        // Changed on both sides since: each keeps its song.
        adjust("b", 500)
        server.put("lyric_offset", offsets("a" to 200, "b" to 1000, "elsewhere" to 300))
        repo.syncPlayback(server, prefs)
        assertEquals(200L, here("a"))
        assertEquals(mapOf("a" to 200, "b" to 1500, "elsewhere" to 300), cloud())

        // The song arrives later, and one leaves the library.
        repo.db.upsertTracks(listOf(online("elsewhere")))
        repo.syncPlayback(server, prefs)
        assertEquals(300L, here("elsewhere"))
        repo.removeTracksFromLibrary(listOf("src:4:demo:a"))
        adjust("b", -500)
        repo.syncPlayback(server, prefs)
        assertEquals(mapOf("a" to 200, "b" to 1000, "elsewhere" to 300), cloud())

        // A reset travels both ways, the last one too.
        server.put("lyric_offset", offsets("b" to 1000))
        repo.syncPlayback(server, prefs)
        assertEquals(0L, here("elsewhere"))
        adjust("b", -1000)
        repo.syncPlayback(server, prefs)
        assertEquals(emptyMap<String, Int>(), cloud())
        val version = server.version
        repo.syncPlayback(server, prefs)
        assertEquals("没有改动时不应再上传", version, server.version)
    }

    @Test
    fun aCloudPutBackFromABackupGetsWhatItLost() = runBlocking {
        val repo = repository()
        val server = PlaybackCloud()
        val prefs = CloudSyncScopePrefs(syncLyricOffsets = true, syncHistory = true)
        fun adjust(key: String, by: Long) = repo.saveLyricsPrefs(repo.loadLyricsPrefs().adjustOffset("src:4:demo:$key", by))
        repo.db.upsertTracks(listOf(online("a"), online("b"), online("c")))
        adjust("a", 100)
        adjust("c", 300)
        repo.syncPlayback(server, prefs)
        val backup = server.goBack()
        // Reset, changed, added after the backup. One of the songs is not on this phone.
        adjust("c", -300)
        adjust("a", 100)
        adjust("b", 500)
        repo.db.putState("cloud_bound_at", "1")
        repo.recordRecentPlay("src:4:demo:b")
        repo.syncPlayback(server, prefs)
        server.put("lyric_offset", offsets("a" to 200, "b" to 500, "elsewhere" to 700))
        repo.syncPlayback(server, prefs)

        backup()
        repo.syncPlayback(server, prefs)
        assertEquals(200L, repo.loadLyricsPrefs().offsetFor("src:4:demo:a"))
        assertEquals(mapOf("a" to 200, "b" to 500, "elsewhere" to 700),
            server.offsets().mapKeys { it.key.substringAfter('\u0000') } - "c")
        assertEquals("b", server.payload("history").getJSONArray("songs").getJSONObject(0).getString("key"))
        val version = server.version
        repo.syncPlayback(server, prefs)
        assertEquals("没有改动时不应再上传", version, server.version)
    }

    @Test
    fun anUpdatedAppReadsTheCloudOffsetsBeforeSendingItsOwn() = runBlocking {
        val repo = repository()
        val server = PlaybackCloud()
        server.put("lyric_offset", offsets("a" to 100, "elsewhere" to 300))
        repo.db.upsertTracks(listOf(online("a"), online("b")))
        // What earlier versions left: the cursor is past the cloud's offsets, which were never applied.
        repo.db.putState("cloud_optional", JSONObject().put("after", server.version).toString())
        repo.saveLyricsPrefs(repo.loadLyricsPrefs().adjustOffset("src:4:demo:b", 500))
        repo.syncPlayback(server, CloudSyncScopePrefs(syncLyricOffsets = true))
        assertEquals(mapOf("demo\u0000a" to 100, "demo\u0000b" to 500, "demo\u0000elsewhere" to 300), server.offsets())
        assertEquals(100L, repo.loadLyricsPrefs().offsetFor("src:4:demo:a"))
    }

    @Test
    fun ownReplyAfterTimeoutDoesNotAcknowledgeNewEdits() = runBlocking {
        val prefs = CloudSyncScopePrefs(syncHistory = true, syncProgress = true, syncQueue = true)
        val repo = repository()
        val server = PlaybackCloud()
        val tracks = listOf(online("one"), online("two"))
        repo.db.putState("cloud_bound_at", "1")
        repo.db.upsertTracks(tracks)
        val keys = tracks.map { it.identityKey }
        repo.savePlaybackSnapshot(keys, 0, 4200, PlayMode.SEQUENTIAL)
        repo.recordRecentPlay(keys.first())
        var lost = false
        try {
            repo.cloud.syncPlayback(repo, device, prefs, connected = { true }, check = ::allFine) { after, items ->
                server.exchange(after, items)
                CoreResult(false, code = "timeout")
            }
        } catch (failure: CloudSyncFailure) {
            assertEquals("timeout", failure.code)
            lost = true
        }
        assertTrue(lost)
        assertEquals(3L, server.version)
        repo.savePlaybackSnapshot(keys + keys.first(), 2, 6800, PlayMode.SEQUENTIAL)
        repo.recordRecentPlay(keys.last())
        repo.syncPlayback(server, prefs)
        val payload = server.payload("queue")
        assertEquals(3, payload.getJSONArray("songs").length())
        assertEquals(2, payload.getInt("index"))
        assertEquals(6800L, payload.getLong("positionMs"))
        assertEquals(6800L, server.payload("progress").getLong("positionMs"))
        assertEquals(2, server.payload("history").getJSONArray("songs").length())
        assertEquals(6L, server.version)
        assertNull(repo.cloud.continuation.value)
        repo.syncPlayback(server, prefs)
        assertEquals(6L, server.version)
    }

    @Test
    fun aRejectedCurrentTrackNeverLendsItsTimeToANeighbour() = runBlocking {
        val repo = repository()
        val tracks = listOf(online("one"), online("reject"), online("two"))
        repo.db.upsertTracks(tracks)
        repo.db.putState("cloud_bound_at", "1")
        repo.cloud.playbackTouched()
        val prefs = CloudSyncScopePrefs(syncProgress = true, syncQueue = true)
        val server = PlaybackCloud()
        suspend fun sync(index: Int) {
            repo.savePlaybackSnapshot(tracks.map { it.identityKey }, index, 314, PlayMode.SEQUENTIAL)
            repo.cloud.syncPlayback(repo, device, prefs, connected = { true }, check = { rows ->
                CoreResult(true, rows.map { CheckedChange(it, if (it.song?.key == "reject") "unsupported" else "") })
            }) { after, items -> server.exchange(after, items) }
        }
        sync(1)
        assertEquals(0L, server.version)
        sync(2)
        assertEquals(2L, server.version)
        val queue = server.payload("queue")
        assertEquals(1, queue.getInt("index"))
        assertEquals("two", queue.getJSONArray("songs").getJSONObject(1).getString("key"))
        assertEquals(314, queue.getInt("positionMs"))
    }

    @Test
    fun changingMemberDuringStorageFailureStopsReadOnlyRetry() = runBlocking {
        val repo = repository()
        val mine = online("mine")
        repo.db.upsertTracks(listOf(mine))
        repo.db.putState("cloud_bound_at", "1")
        repo.recordRecentPlay(mine.identityKey)
        var connected = true
        var calls = 0
        repo.cloud.syncPlayback(repo, device, CloudSyncScopePrefs(syncHistory = true),
            connected = { connected }, check = ::allFine) { _, items ->
            calls++
            assertTrue(items.isNotEmpty())
            connected = false
            CoreResult(false, code = "storage_full")
        }
        assertEquals(1, calls)
        assertEquals("{}", repo.db.getState("cloud_optional", "{}"))
    }

    @Test
    fun importedRowsCannotHideDeviceRevocation() = runBlocking {
        val repo = repository()
        val prefs = CloudSyncScopePrefs()
        val failure = runCatching {
            repo.syncImports(device, prefs, { _, _, _, _ -> CoreResult(false, code = "unauthorized") }) { _, _ -> true }
        }.exceptionOrNull()
        assertEquals("unauthorized", (failure as? CloudSyncFailure)?.code)
        assertTrue(repo.db.getState("cloud_imports_cursor").isEmpty())
    }

    @Test
    fun playbackSkippedByTheCloudIsSentAgain() = runBlocking {
        val prefs = CloudSyncScopePrefs(syncHistory = true, syncProgress = true)
        for (newerThere in listOf(false, true)) {
            val repo = repository()
            val server = PlaybackCloud()
            repo.db.putState("cloud_optional", JSONObject().put("after", 0L).toString())
            repo.db.putState("cloud_bound_at", "1")
            repo.db.upsertTracks(listOf(online("mine")))
            repo.savePlaybackSnapshot(listOf("src:4:demo:mine"), 0, 5000L, PlayMode.SEQUENTIAL)
            repo.recordRecentPlay("src:4:demo:mine")
            val theirs = CloudSyncCoordinator.cloudSongToJson(CloudSyncCoordinator.sanitizeSongForCloud(online("theirs")))
            // The other device's clock is wrong by hours, only the server's count matters.
            repo.db.putState("cloud_local_playback_at", (System.currentTimeMillis() - 30_000).toString())
            val age = if (newerThere) 0L else 60L
            val at = if (newerThere) 1L else System.currentTimeMillis() / 1000 + 9999
            server.put("progress", JSONObject().put("song", theirs).put("positionMs", 1L).put("updatedAt", at).put("deviceName", "PC"), ageSeconds = age)
            server.put("history", JSONObject().put("songs", JSONArray().put(theirs)).put("updatedAt", at))

            repo.syncPlayback(server, prefs)
            val kept = server.payload("progress").getJSONObject("song").getString("key")
            assertEquals(if (newerThere) "theirs" else "mine", kept)
            assertEquals("mine", server.payload("history").getJSONArray("songs").getJSONObject(0).getString("key"))
            val version = server.version
            repo.syncPlayback(server, prefs)
            assertEquals("没有改动时不应再上传", version, server.version)
            repo.db.close()
            opened.clear()
            context.getDatabasePath("x").parentFile!!.listFiles()!!.forEach { it.deleteRecursively() }
        }
    }

    @Test
    fun aRemovedSongCanBeAddedAndLikedAgain() = runBlocking {
        val repo = repository()
        val songs = listOf(track("a"), track("b"))
        val playlist = repo.createPlaylist("歌单")
        repo.addTracksToPlaylist(playlist.id, songs)
        repo.toggleFavorite(songs[0])
        repo.removeTracksFromLibrary(listOf("a"))
        assertEquals(1 to 0, repo.addTracksToPlaylist(playlist.id, listOf(songs[0])))
        assertEquals(listOf("a", "b"), repo.getPlaylistTracks(playlist.id).map { it.identityKey })
        repo.removeTracksFromLibrary(listOf("a"))
        assertTrue(repo.toggleFavorite(songs[0]))
        assertEquals(setOf("a"), repo.db.getFavoriteKeys())
    }

    private fun failOnWrite(db: CloudyDatabase, number: Int, table: String) {
        var left = number
        db.writableDatabase.beforeWrite = { sql ->
            if (table in sql && --left == 0) throw SQLiteException("database or disk is full")
        }
    }

    @Test
    fun aFailedReimportLeavesThePlaylistAsItWas() = runBlocking {
        val repo = repository()
        val old = ImportPlan(List(4) { track("old$it") }, 0, 0)
        val playlist = repo.commitPlaylistImport("歌单", old) { record(it.id, 0).copy(items = old.tracks.map { t -> item(t) }) }
        val before = repo.loadPlaylistImportRecords()!!.records.getValue(playlist.id)
        val pending = repo.db.getPendingSyncOps().size
        val plan = ImportPlan(List(4) { track("new$it") }, 0, 0)
        val next = before.copy(items = plan.tracks.map(::item))

        failOnWrite(repo.db, 6, "playlist_tracks")
        assertTrue(runCatching { repo.reimportPlaylist(before, plan, next) }.isFailure)
        repo.db.writableDatabase.beforeWrite = null
        assertEquals(old.tracks.map { it.identityKey }, repo.getPlaylistTracks(playlist.id).map { it.identityKey })
        assertEquals(before, repo.loadPlaylistImportRecords()!!.records[playlist.id])
        assertEquals(pending, repo.db.getPendingSyncOps().size)

        // A song added by hand stays when the import succeeds.
        repo.addTrackToPlaylist(playlist.id, track("manual"))
        assertEquals(5, repo.reimportPlaylist(before, plan, next).total)
        assertEquals(listOf("new0", "new1", "new2", "new3", "manual"), repo.getPlaylistTracks(playlist.id).map { it.identityKey })
        assertEquals(next, repo.loadPlaylistImportRecords()!!.records[playlist.id])
    }

    @Test
    fun reimportLeavesOutSongsTheUserRemoved() = runBlocking {
        val repo = repository()
        val file = ImportPlan(List(4) { track("s$it") }, 0, 0)
        val waiting = TrackItem(identityKey = "import:w", title = "没有音频", artist = "歌手", sourceId = "import", sourceKey = "w")
        val playlist = repo.commitPlaylistImport("歌单", file.copy(tracks = file.tracks + waiting)) {
            record(it.id, 0).copy(items = file.tracks.map(::item) + ImportTrackRecord(id = "${it.id}:4:import:w",
                rawTitle = "没有音频", rawArtist = "歌手", status = ImportTrackStatus.PENDING, matchedIdentityKey = "",
                placeholderKey = waiting.identityKey))
        }
        suspend fun saved() = repo.loadPlaylistImportRecords()!!.records.getValue(playlist.id)
        suspend fun keys() = repo.getPlaylistTracks(playlist.id).map { it.identityKey }
        suspend fun again(tracks: List<TrackItem>) =
            repo.reimportPlaylist(saved(), ImportPlan(tracks, 0, 0), saved().copy(items = tracks.map(::item)))
        repo.savePlaylistImportRecord(saved().let { r -> r.copy(items = r.items.map { if (it.id == "s2") it.copy(locked = true) else it }) })
        repo.removeTracksFromPlaylist(playlist.id, listOf(track("s1"), track("s2"), waiting))

        // The removed songs are a plain match, a locked match and one whose audio only turned up now.
        val found = track("found").copy(title = "没有音频", artist = "歌手")
        assertEquals(3, again(file.tracks + found).skipped)
        assertEquals(listOf("s0", "s3"), keys())

        // Still left out after an import file without them, and the rest updates as before.
        assertEquals(0, again(listOf(track("s0"), track("s5"))).skipped)
        assertEquals(listOf("s0", "s5"), keys())
        assertEquals(3, again(file.tracks + found + track("s5")).skipped)
        assertEquals(setOf("s0", "s3", "s5"), keys().toSet())

        // Added back by hand, the song belongs to the playlist again.
        repo.addTrackToPlaylist(playlist.id, track("s1"))
        assertEquals(2, again(file.tracks + found).skipped)
        assertEquals(setOf("s0", "s1", "s3"), keys().toSet())
    }

    @Test
    fun scannedFilesOfTwoPhonesHaveDifferentKeys() {
        val tag = LocalAudioScanner.deviceTag("a1")
        assertEquals(tag, LocalAudioScanner.deviceTag("a1"))
        assertFalse(tag == LocalAudioScanner.deviceTag("b2"))
    }

    private fun item(t: TrackItem) = ImportTrackRecord(
        id = t.identityKey, rawTitle = t.title, rawArtist = t.artist,
        status = ImportTrackStatus.MATCHED, matchedIdentityKey = t.identityKey,
    )

    @Test
    fun aFailedBatchRemovalRemovesNothing() = runBlocking {
        val repo = repository()
        val songs = List(5) { track("$it") }
        val playlist = repo.createPlaylist("歌单")
        repo.addTracksToPlaylist(playlist.id, songs)
        failOnWrite(repo.db, 3, "DELETE FROM playlist_tracks")
        assertTrue(runCatching { repo.removeTracksFromPlaylist(playlist.id, songs.take(4)) }.isFailure)
        repo.db.writableDatabase.beforeWrite = null
        assertEquals(5, repo.getPlaylistTracks(playlist.id).size)
        repo.removeTracksFromPlaylist(playlist.id, songs.take(4))
        assertEquals(listOf("4"), repo.getPlaylistTracks(playlist.id).map { it.identityKey })
    }

    @Test
    fun savingOnlyThePositionLeavesTheQueueRowAlone() = runBlocking {
        val repo = repository()
        repo.db.upsertTracks(listOf(track("a"), track("b")))
        assertFalse(repo.hasResumableQueue())
        repo.savePlaybackSnapshot(listOf("a", "b"), 0, 0L, PlayMode.SEQUENTIAL)
        val from = repo.db.writableDatabase.statements.size
        repo.savePlaybackSnapshot(null, 1, 42_000L, PlayMode.REPEAT_ALL)
        assertTrue(repo.db.writableDatabase.statements.drop(from).none { "play_queue" in it })
        val snapshot = repo.loadPlaybackSnapshot()!!
        assertEquals(listOf("a", "b"), snapshot.queue.map { it.identityKey })
        assertEquals(1, snapshot.index)
        assertEquals(42_000L, snapshot.positionMs)
        assertTrue(repo.hasResumableQueue())
        repo.removeTracksFromLibrary(listOf("a", "b"))
        assertFalse(repo.hasResumableQueue())
    }

    @Test
    fun aSongTappedInTheCarPlaysOnThroughItsList() = runBlocking {
        val repo = repository()
        val songs = List(300) { track("local:$it") }
        val playlist = repo.createPlaylist("歌单")
        repo.addTracksToPlaylist(playlist.id, songs)
        val parent = CloudyAutoBrowseTree.PREFIX_PLAYLIST + playlist.id
        val tapped = CloudyAutoBrowseTree.selection(repo, CloudyAutoBrowseTree.listedId(parent, "local:2"), "")
        assertEquals(2, tapped.index)
        assertEquals(songs.map { it.identityKey }, tapped.tracks.map { it.identityKey })
        assertEquals("local:2", CloudyAutoBrowseTree.resolveTrackItem(repo, CloudyAutoBrowseTree.listedId(parent, "local:2"))?.identityKey)
        // IDs handed out by earlier versions still play the one song.
        assertEquals(listOf("local:2"), CloudyAutoBrowseTree.selection(repo, CloudyAutoBrowseTree.PREFIX_TRACK + "local:2", "").tracks.map { it.identityKey })
        assertTrue(CloudyAutoBrowseTree.selection(repo, "", "没有这首歌").tracks.isEmpty())
        assertEquals(listOf("歌local:42"), CloudyAutoBrowseTree.selection(repo, "", "歌local:42").tracks.map { it.title })
    }

    @Test
    fun anotherPhonesSongWithTheSameKeyIsNotMixedUpWithOurs() = runBlocking {
        val repo = repository()
        val ours = scanned(1).copy(title = "晴天", durationMs = 269_000)
        repo.db.upsertTracks(listOf(ours))
        val playlist = repo.createPlaylist("歌单")
        val theirs = CloudSong("local", "ms:1", "海阔天空", "Beyond", "", 326_000)
        val third = CloudSong("local", "ms:1", "稻香", "周杰伦", "", 223_000)
        for (song in listOf(theirs, third)) {
            repo.receive("add", "likes", song)
            repo.receive("add", playlist.id, song)
        }
        assertEquals(setOf("海阔天空", "稻香"), repo.db.getFavoriteTracks().map { it.title }.toSet())
        assertEquals(listOf("海阔天空", "稻香"), repo.getPlaylistTracks(playlist.id).map { it.title })

        repo.toggleFavorite(ours)
        repo.addTracksToPlaylist(playlist.id, listOf(ours))
        for (list in listOf("likes", playlist.id)) repo.receive("remove", list, theirs)
        assertEquals(setOf("晴天", "稻香"), repo.db.getFavoriteTracks().map { it.title }.toSet())
        assertEquals(listOf("稻香", "晴天"), repo.getPlaylistTracks(playlist.id).map { it.title })

        // Our own song still comes back as itself, also after its title was edited there.
        for (list in listOf("likes", playlist.id)) {
            repo.receive("remove", list, CloudSong("local", "ms:1", "晴天 (修正)", "周杰伦", "", 269_000))
        }
        assertEquals(listOf("稻香"), repo.db.getFavoriteTracks().map { it.title })
        assertEquals(listOf("稻香"), repo.getPlaylistTracks(playlist.id).map { it.title })
    }

    @Test
    fun aPendingEditDoesNotSwallowAnotherPhonesSongWithTheSameKey() {
        val ours = CloudSong("local", "ms:1", "晴天", "周杰伦", "", 269_000)
        assertFalse(sameRecording(ours, ours.copy(title = "海阔天空", duration = 326_000)))
        assertTrue(sameRecording(ours, ours.copy(duration = 0)))
        assertTrue(sameRecording(ours, ours.copy(title = "")))
        // Online keys mean the same song everywhere, whatever it is called.
        assertTrue(sameRecording(ours.copy(source = "netease"), ours.copy(source = "netease", title = "Sunny Day", duration = 1)))
    }

    @Test
    fun reimportReplacesThePlaceholderOnceItsAudioIsThere() = runBlocking {
        val repo = repository()
        val placeholder = TrackItem(identityKey = "import:x", title = "稻香", artist = "周杰伦", sourceId = "import", sourceKey = "imp-x")
        val playlist = repo.commitPlaylistImport("歌单", ImportPlan(listOf(placeholder), 0, 0)) {
            record(it.id, 0).copy(items = listOf(ImportTrackRecord(id = "${it.id}:0:import:x", rawTitle = "稻香", rawArtist = "周杰伦",
                status = ImportTrackStatus.PENDING, matchedIdentityKey = "", placeholderKey = placeholder.identityKey)))
        }
        val manual = scanned(7)
        repo.addTracksToPlaylist(playlist.id, listOf(manual))
        val before = repo.loadPlaylistImportRecords()!!.records.getValue(playlist.id)
        val found = scanned(9).copy(title = "稻香")
        val plan = ImportPlan(listOf(found), 0, 0)
        repo.reimportPlaylist(before, plan, plan.importRecord(playlist.id, null, "", 1L, before))
        assertEquals(setOf("local:ms:9", "local:ms:7"), repo.getPlaylistTracks(playlist.id).map { it.identityKey }.toSet())
    }

    @Test
    fun scanningTheDownloadFolderDoesNotListDownloadsTwice() {
        val db = open()
        val download = TrackItem(identityKey = "local:dl:a", title = "下载", artist = "歌手", uri = "content://docs/a", sourceKey = "dl:src:a")
        val scannedAgain = TrackItem(identityKey = "local:saf:a", title = "下载", artist = "歌手", uri = "content://docs/a", sourceKey = "saf:a")
        val other = scannedAgain.copy(identityKey = "local:saf:b", uri = "content://docs/b", sourceKey = "saf:b")
        db.upsertTracks(listOf(download))
        db.importSafTracks(listOf(scannedAgain, other), rescan = true)
        assertEquals(setOf("local:dl:a", "local:saf:b"), db.getAllTracks().map { it.identityKey }.toSet())
    }
}
