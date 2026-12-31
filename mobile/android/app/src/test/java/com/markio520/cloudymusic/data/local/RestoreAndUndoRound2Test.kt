package com.markio520.cloudymusic.data.local

import android.content.Context
import android.content.ContextWrapper
import android.database.sqlite.SQLiteException
import com.markio520.cloudymusic.core.CheckedChange
import com.markio520.cloudymusic.core.CloudChange
import com.markio520.cloudymusic.core.CloudDevice
import com.markio520.cloudymusic.core.CoreResult
import com.markio520.cloudymusic.core.ExchangeOutcome
import com.markio520.cloudymusic.core.OrderExchange
import com.markio520.cloudymusic.data.CloudyRepository
import com.markio520.cloudymusic.data.cloud.BackupRestoreScope
import com.markio520.cloudymusic.data.cloud.CloudSyncCoordinator as Sync
import com.markio520.cloudymusic.data.cloud.CloudSyncScopePrefs
import com.markio520.cloudymusic.model.TrackItem
import com.markio520.cloudymusic.model.restoreRemovedOrder
import java.io.File
import kotlinx.coroutines.runBlocking
import org.junit.After
import org.junit.Assert.*
import org.junit.Rule
import org.junit.Test
import org.junit.rules.TemporaryFolder

/** R01 across connecting and leaving, R02 for songs hidden from the library. Checks the stored rows. */
class RestoreAndUndoRound2Test {
    @get:Rule val temp = TemporaryFolder()
    private val opened = mutableListOf<CloudyRepository>()

    private fun library(): CloudyRepository {
        val root = temp.newFolder()
        return CloudyRepository(object : ContextWrapper(null) {
            override fun getDatabasePath(name: String) = File(root, name)
            override fun getFilesDir() = root
            override fun getApplicationContext(): Context = this
        }).also { opened += it }
    }

    @After fun close() = opened.forEach { it.db.close() }

    private val libraryOnly = BackupRestoreScope(restorePreferences = false, restoreSources = false, restoreSyncScope = false)
    private fun song(key: String) = TrackItem("src:4:demo:$key", "歌$key", "歌手", durationMs = 1000, sourceId = "demo", sourceKey = key)
    private fun CloudyRepository.connect(member: String) {
        db.putState("cloud_member", member)
        Sync.markFirstConnectConfirmed(db.asKeyValueStore())
        Sync.saveScopePrefs(db.asKeyValueStore(), CloudSyncScopePrefs())
    }
    private fun CloudyRepository.backup() = Sync.serializeBackupSnapshot(cloud.snapshot(library = true))
    private fun CloudyRepository.restoreLibrary(json: String) = assertTrue(cloud.restore(json, libraryOnly).ok)
    private fun CloudyRepository.lists() =
        db.getPlaylists().associate { it.id to db.playlistOrder(it.id).map { k -> k.substringAfterLast(':') } }
    private suspend fun CloudyRepository.list(vararg keys: String) =
        createPlaylist("周末").id.also { addTracksToPlaylist(it, keys.map(::song)) }

    private fun CloudyRepository.rows(sql: String): List<List<String>> = db.readableDatabase.rawQuery(sql, null).use { c ->
        val columns = sql.substringAfter("SELECT ").substringBefore(" FROM").count { it == ',' } + 1
        buildList { while (c.moveToNext()) add(List(columns) { c.getString(it).orEmpty() }) }
    }
    private fun CloudyRepository.everything() = listOf(
        "SELECT id, name, description, pinned_at, updated_at FROM playlists ORDER BY id",
        "SELECT playlist_id, identity_key, position, added_at FROM playlist_tracks ORDER BY playlist_id, position",
        "SELECT identity_key, title, uri FROM tracks ORDER BY identity_key",
        "SELECT op_id, kind, list_id, song_key FROM sync_pending_ops ORDER BY rowid",
        "SELECT k, v FROM kv_state ORDER BY k",
    ).map { rows(it) }

    private fun saved(): String = runBlocking {
        library().run { list("1", "2"); list("3"); list(); backup() }
    }

    @Test fun connectingAndLeavingAgainAndAgainAddsNothing() = runBlocking {
        val json = saved()
        val repo = library()
        val own = repo.list("8")
        repo.connect("one")
        repo.restoreLibrary(json)
        val first = repo.lists()
        assertEquals(4, first.size)
        assertEquals(listOf("8"), first[own])
        repeat(2) {
            repo.cloud.resetConnection()
            repo.cloud.resetConnection()
            val offline = repo.everything()
            repo.restoreLibrary(json)
            assertEquals("未连接", offline, repo.everything())
            repo.connect("one")
            val online = repo.everything()
            repo.restoreLibrary(json)
            assertEquals("重新连接", online, repo.everything())
        }
        assertEquals(first, repo.lists())
    }

    @Test fun restoringOfflineFirstThenConnectedAddsNothing() = runBlocking {
        val json = saved()
        val repo = library()
        repo.restoreLibrary(json)
        val first = repo.lists()
        for (member in listOf("one", "two")) {
            repo.connect(member)
            repo.restoreLibrary(json)
            assertEquals(first, repo.lists())
            repo.cloud.resetConnection()
            repo.restoreLibrary(json)
            assertEquals(first, repo.lists())
        }
    }

    /** One of the restored playlists goes: only that one comes back, once, and a missing song returns to its own list. */
    @Test fun offlineOnlyWhatIsMissingComesBack() = runBlocking {
        val json = saved()
        val repo = library()
        val own = repo.list("8")
        repo.connect("one")
        repo.restoreLibrary(json)
        val gone = repo.lists().entries.single { it.value == listOf("3") }.key
        val kept = repo.lists().entries.single { it.value == listOf("1", "2") }.key
        repo.cloud.resetConnection()
        repo.deletePlaylist(gone)
        repo.renamePlaylist(kept, "改名")
        repo.removeTrackFromPlaylist(kept, song("2"))
        // A failure on the way leaves nothing behind.
        val before = repo.everything()
        val sql = repo.db.writableDatabase
        for (at in listOf(1, 3, 6)) {
            var n = 0
            sql.beforeWrite = { if (++n == at) throw SQLiteException("disk full") }
            assertTrue(runCatching { repo.cloud.restore(json, libraryOnly) }.isFailure)
            sql.beforeWrite = null
            assertEquals("第 $at 次写入失败", before, repo.everything())
        }
        repo.restoreLibrary(json)
        val now = repo.lists()
        assertEquals(4, now.size)
        assertEquals(listOf("1", "2"), now[kept])
        assertEquals("改名", repo.db.getPlaylists().single { it.id == kept }.name)
        assertEquals(listOf("8"), now[own])
        assertEquals(1, now.values.count { it == listOf("3") })
        repo.restoreLibrary(json)
        assertEquals(now, repo.lists())
    }

    /** Both members restored the backup: offline the last one counts, the other only when that one is gone. */
    @Test fun offlineTheLastMemberComesFirst() = runBlocking {
        val json = library().run { list("1"); backup() }
        for (members in listOf(listOf("a", "b"), listOf("b", "a"))) {
            val repo = library()
            val ids = members.map { member ->
                val had = repo.lists().keys
                repo.connect(member)
                repo.restoreLibrary(json)
                repo.cloud.resetConnection()
                (repo.lists().keys - had).single()
            }
            ids.forEach { repo.removeTrackFromPlaylist(it, song("1")) }
            repo.restoreLibrary(json)
            assertEquals(mapOf(ids[0] to emptyList(), ids[1] to listOf("1")), repo.lists())
            repo.deletePlaylist(ids[1])
            repo.restoreLibrary(json)
            assertEquals(mapOf(ids[0] to listOf("1")), repo.lists())
        }
    }

    /** Another member's sync gives the restored playlist a new ID. It stays the one of the backup. */
    @Test fun anIdChangedUnderAnotherMemberIsStillFound() = runBlocking {
        val json = library().run { list("1"); backup() }
        val repo = library()
        repo.connect("one")
        repo.restoreLibrary(json)
        val id = repo.lists().keys.single()
        repo.cloud.resetConnection()
        repo.connect("two")
        val history = mutableListOf(CloudChange("c", "create", id, name = "周末"), CloudChange("d", "delete", id))
        repo.cloud.requestRejoin()
        repo.syncLibrary(
            CloudDevice("https://cloud.invalid", "t", "l"), CloudSyncScopePrefs(),
            exchange = { _, after, changes ->
                changes.filter { new -> history.none { it.id == new.id } }.forEach(history::add)
                CoreResult(true, history.drop(after.toInt()).take(100).let { ExchangeOutcome(after + it.size, it) })
            },
            exchangeOrder = { _, after, updates -> CoreResult(true, OrderExchange(true, after, emptyList(), updates.size, emptyList())) },
            check = { ops -> CoreResult(true, ops.map { CheckedChange(it, "") }) },
        ) { _, _ -> true }.also { assertTrue(it.error, it.ok) }
        val moved = repo.lists()
        assertNotEquals(id, moved.keys.single())
        repo.cloud.resetConnection()
        repo.restoreLibrary(json)
        assertEquals("未连接", moved, repo.lists())
        repo.connect("one")
        repo.restoreLibrary(json)
        assertEquals("原成员", moved, repo.lists())
    }

    private fun download(uri: String, title: String) = TrackItem(
        "local:dl:7", title, "歌手", "专辑", 1000, uri, "file:///cover/$title", sourceKey = "dl:7", format = "FLAC",
        lyricsText = "词$title", addedAt = 5,
    )
    /** The row as it is stored, without anything filled in from another one. */
    private fun CloudyRepository.stored(key: String): TrackItem? = db.readableDatabase.rawQuery(
        "SELECT title, artist, album, duration_ms, uri, cover_uri, source_id, source_key, format, bitrate_kbps, sample_rate_hz," +
            " lyrics_text, raw_source_json, added_at, scan_root, start_ms, end_ms, unsupported, origin_source, origin_key" +
            " FROM tracks WHERE identity_key = ?", arrayOf(key),
    ).use { c ->
        if (!c.moveToFirst()) null else TrackItem(
            identityKey = key, title = c.getString(0), artist = c.getString(1), album = c.getString(2), durationMs = c.getLong(3),
            uri = c.getString(4), coverUri = c.getString(5), sourceId = c.getString(6), sourceKey = c.getString(7),
            format = c.getString(8), bitrateKbps = c.getInt(9), sampleRateHz = c.getInt(10), lyricsText = c.getString(11),
            rawSourceJson = c.getString(12), addedAt = c.getLong(13), scanRoot = c.getString(14), startMs = c.getLong(15),
            endMs = c.getLong(16), unsupported = c.getInt(17) != 0, originSource = c.getString(18), originKey = c.getString(19),
        )
    }

    private suspend fun CloudyRepository.undo(id: String, change: CloudyRepository.PlaylistRemoval) =
        undoPlaylistRemoval(id, change.removed) { now -> restoreRemovedOrder(now, change.before, change.removed.map { it.identityKey }) }

    @Test fun aHiddenDownloadKeepsItsNewerRecordOnEveryWayIntoAList() = runBlocking {
        val ways = listOf<suspend (CloudyRepository, TrackItem) -> Unit>(
            { repo, old -> repo.addTracksToPlaylist(repo.createPlaylist("二").id, listOf(old)) },
            { repo, old -> repo.toggleFavorite(old) },
            { repo, old -> repo.setFavoriteBatch(listOf(old), true) },
        )
        for (way in ways) {
            val repo = library()
            val new = download("file:///new.flac", "New")
            repo.db.upsertTracks(listOf(new))
            repo.db.removeTracks(listOf(new.identityKey))
            way(repo, download("file:///old.flac", "Old"))
            assertEquals(new, repo.stored(new.identityKey))
            assertNull(repo.db.hiddenTrack(new.identityKey))
        }
    }

    /** The hidden record does not say everything. An undo without news in between loses nothing. */
    @Test fun undoOfAnUnchangedHiddenDownloadRestoresTheWholeRow() = runBlocking {
        val repo = library()
        val whole = download("file:///a.flac", "A").copy(unsupported = true, scanRoot = "r", startMs = 3, endMs = 700, rawSourceJson = "{}")
        repo.db.upsertTracks(listOf(whole))
        val id = repo.createPlaylist("一").id
        repo.addTracksToPlaylist(id, listOf(whole))
        val change = repo.removeTracksFromPlaylist(id, listOf(whole))
        repo.db.removeTracks(listOf(whole.identityKey))
        repo.undo(id, change)
        assertEquals(whole, repo.stored(whole.identityKey))
    }

    /** Of a scanned song only the names are remembered. The newer ones win, the file comes from the undo. */
    @Test fun undoOfAHiddenScannedSongKeepsTheNewerNames() = runBlocking {
        val repo = library()
        val old = TrackItem("local:ms:1", "Old", "旧", "旧专辑", 1000, "content://media/1", sourceKey = "ms:1", addedAt = 5, scanRoot = "r")
        val id = repo.createPlaylist("一").id
        val other = repo.createPlaylist("二").id
        for (list in listOf(id, other)) repo.addTracksToPlaylist(list, listOf(old))
        val change = repo.removeTracksFromPlaylist(id, listOf(old))
        repo.db.upsertTracks(listOf(old.copy(title = "New", artist = "新", album = "新专辑")))
        repo.db.removeTracks(listOf(old.identityKey))
        repo.undo(id, change)
        assertEquals(old.copy(title = "New", artist = "新", album = "新专辑"), repo.stored(old.identityKey))
        assertEquals("New", repo.db.getPendingSyncOps().last { it.list == id }.song?.title)
    }

    /** As before, a backup does not bring the file of a hidden download back. */
    @Test fun aBackupLeavesTheFileOfAHiddenDownloadHidden() = runBlocking {
        val repo = library()
        val file = download("file:///a.flac", "A")
        val id = repo.createPlaylist("一").id
        repo.addTracksToPlaylist(id, listOf(file))
        val json = repo.backup()
        repo.deletePlaylist(id)
        repo.db.removeTracks(listOf(file.identityKey))
        repo.restoreLibrary(json)
        assertEquals("", repo.stored(file.identityKey)!!.uri)
        assertEquals(listOf(listOf(file.identityKey)), repo.rows("SELECT identity_key FROM hidden_tracks"))
    }

    /** Its own cover and lyrics come back, the borrowed file still plays. */
    @Test fun undoOfABorrowedFileKeepsWhatIsItsOwn() = runBlocking {
        val repo = library()
        val file = TrackItem("local:ms:1", "曲", "甲", durationMs = 1000, uri = "content://media/1", coverUri = "content://cover/1",
            sourceKey = "ms:1", format = "MP3", lyricsText = "本机歌词", addedAt = 5)
        val foreign = TrackItem("src:5:local:ms:77", "曲", "甲", durationMs = 1000, sourceKey = "ms:77", lyricsText = "自己的词", addedAt = 5)
        repo.db.upsertTracks(listOf(file, foreign))
        repo.db.linkForeignSongs()
        val id = repo.createPlaylist("一").id
        repo.addTracksToPlaylist(id, listOf(foreign))
        val change = repo.removeTracksFromPlaylist(id, repo.getPlaylistTracks(id))
        repo.db.removeTracks(listOf(foreign.identityKey))
        repo.undo(id, change)
        assertEquals(foreign, repo.stored(foreign.identityKey))
        val shown = repo.getPlaylistTracks(id).single()
        assertEquals(listOf("content://media/1", "content://cover/1", ""), listOf(shown.uri, shown.coverUri, shown.lyricsText))
        val loaded = repo.db.getTrack(foreign.identityKey)!!
        assertEquals(listOf("content://media/1", "content://cover/1", "自己的词"), listOf(loaded.uri, loaded.coverUri, loaded.lyricsText))
        assertEquals(file, repo.stored(file.identityKey))
    }
}
