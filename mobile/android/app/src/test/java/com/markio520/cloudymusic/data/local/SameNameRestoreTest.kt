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
import com.markio520.cloudymusic.data.cloud.CloudSyncFailure
import com.markio520.cloudymusic.data.cloud.CloudSyncScopePrefs
import com.markio520.cloudymusic.model.PlaylistItem
import com.markio520.cloudymusic.model.TrackItem
import java.io.File
import kotlinx.coroutines.runBlocking
import org.junit.After
import org.junit.Assert.*
import org.junit.Rule
import org.junit.Test
import org.junit.rules.TemporaryFolder

/** R01: playlists are told apart by ID, a name alone never joins two of them. Checks the stored rows. */
class SameNameRestoreTest {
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

    private fun CloudyRepository.rows(sql: String): List<List<String>> = db.readableDatabase.rawQuery(sql, null).use { c ->
        val columns = sql.substringAfter("SELECT ").substringBefore(" FROM").count { it == ',' } + 1
        buildList { while (c.moveToNext()) add(List(columns) { c.getString(it).orEmpty() }) }
    }

    /** Stored details of every playlist: name, description, pin and its songs by position. */
    private fun CloudyRepository.stored() = rows("SELECT id, name, description, pinned_at FROM playlists ORDER BY id").associate { row ->
        row[0] to (row.drop(1) + rows("SELECT identity_key FROM playlist_tracks WHERE playlist_id = '${row[0]}' ORDER BY position")
            .map { it[0].substringAfterLast(':') })
    }

    private fun CloudyRepository.everything() = listOf(
        "SELECT id, name, description, pinned_at, updated_at FROM playlists ORDER BY id",
        "SELECT playlist_id, identity_key, position, added_at FROM playlist_tracks ORDER BY playlist_id, position",
        "SELECT identity_key, title, uri FROM tracks ORDER BY identity_key",
        "SELECT identity_key, record FROM hidden_tracks ORDER BY identity_key",
        "SELECT identity_key, position FROM favorites ORDER BY position",
        "SELECT op_id, kind, list_id, song_key FROM sync_pending_ops ORDER BY rowid",
        "SELECT k, v FROM kv_state ORDER BY k",
    ).map { rows(it) }

    private fun CloudyRepository.ops(kind: String, list: String) =
        db.getPendingSyncOps().filter { it.kind == kind && it.list == list }

    private fun CloudyRepository.connect(member: String) {
        db.putState("cloud_member", member)
        Sync.markFirstConnectConfirmed(db.asKeyValueStore())
        Sync.saveScopePrefs(db.asKeyValueStore(), CloudSyncScopePrefs())
        assertTrue(cloud.confirmed)
    }

    private suspend fun CloudyRepository.playlist(name: String, description: String, pinnedAt: Long, vararg keys: String): PlaylistItem =
        createPlaylist(name).also { list ->
            addTracksToPlaylist(list.id, keys.sorted().map(::song))
            reorderPlaylistTracks(list.id, keys.map { song(it).identityKey })
            db.updatePlaylistDetails(list.id, description, "", pinnedAt)
        }

    private fun CloudyRepository.backup() = Sync.serializeBackupSnapshot(cloud.snapshot(library = true))
    private fun CloudyRepository.restoreLibrary(json: String) = assertTrue(cloud.restore(json, libraryOnly).ok)

    private fun roundTrip(second: String) = runBlocking {
        val repo = library()
        val a = repo.playlist("周末", "早上", 7, "3", "1", "2")
        val b = repo.playlist(second, "晚上", 0, "9", "1")
        val before = repo.stored()
        val json = repo.backup()
        val preview = Sync.parseBackupSnapshot(json)
        repo.deletePlaylist(a.id)
        repo.deletePlaylist(b.id)
        val other = repo.playlist("本机", "不在备份里", 5, "8")
        val untouched = repo.stored().getValue(other.id)
        val waiting = repo.db.getPendingSyncOps()
        repo.restoreLibrary(json)
        assertEquals(before + (other.id to untouched), repo.stored())
        assertEquals("预览数量", preview.playlistsCount, repo.stored().size - 1)
        val queued = repo.db.getPendingSyncOps().drop(waiting.size)
        for ((id, keys) in listOf(a.id to listOf("3", "1", "2"), b.id to listOf("9", "1"))) {
            assertEquals(1, queued.count { it.kind == "create" && it.list == id })
            assertEquals(keys, queued.filter { it.kind == "add" && it.list == id }.map { it.song?.key })
            assertTrue(id in repo.db.pendingOrders())
        }
        assertEquals(setOf(a.id, b.id), queued.map { it.list }.toSet())
    }

    @Test fun twoPlaylistsWithOneNameComeBackAsTwo() = roundTrip("周末")

    @Test fun playlistsWithDifferentNamesComeBackAsTwo() = roundTrip("工作日")

    @Test fun anUnrelatedPlaylistWithTheSameNameGetsNothing() = runBlocking {
        for (connected in listOf(false, true)) {
            val old = library()
            val saved = old.playlist("周末", "旧手机", 3, "2", "1")
            val json = old.backup()
            val repo = library()
            val empty = repo.createPlaylist("周末")
            if (connected) repo.connect("one")
            val before = repo.stored().getValue(empty.id)
            repo.restoreLibrary(json)
            val now = repo.stored()
            assertEquals(2, now.size)
            assertEquals(before, now[empty.id])
            assertTrue(repo.ops("add", empty.id).isEmpty())
            assertFalse(empty.id in repo.db.pendingOrders())
            assertEquals(listOf("周末", "旧手机", "3", "2", "1"), (now - empty.id).values.single())
            assertEquals("只在未连接时沿用原 ID", !connected, saved.id in now)
        }
    }

    @Test fun restoringTwiceChangesNothing() = runBlocking {
        for (connected in listOf(false, true)) {
            val old = library()
            old.playlist("周末", "早上", 1, "1", "2")
            old.playlist("周末", "晚上", 2, "3")
            old.playlist("周末", "空的", 0)
            old.toggleFavorite(song("1"))
            val json = old.backup()
            val repo = library()
            if (connected) repo.connect("one")
            repo.restoreLibrary(json)
            val before = repo.everything()
            assertEquals(3, repo.stored().size)
            assertEquals(old.stored().values.toSet(), repo.stored().values.toSet())
            repeat(2) { repo.restoreLibrary(json) }
            assertEquals(before, repo.everything())
        }
    }

    @Test fun theSameIdKeepsWhatIsHereAndTakesOnlyMissingSongs() = runBlocking {
        for (connected in listOf(false, true)) {
            val repo = library()
            val list = repo.playlist("周末", "早上", 7, "1", "2", "3")
            val json = repo.backup()
            repo.renamePlaylist(list.id, "改名")
            repo.db.updatePlaylistDetails(list.id, "新描述", "", 0)
            repo.removeTrackFromPlaylist(list.id, song("2"))
            repo.addTrackToPlaylist(list.id, song("4"))
            if (connected) repo.connect("one")
            repo.restoreLibrary(json)
            assertEquals(mapOf(list.id to listOf("改名", "新描述", "0", "1", "3", "4", "2")), repo.stored())
        }
    }

    @Test fun aMissingFileKeepsItsPlaceThroughBackupAndRestore() = runBlocking {
        val repo = library()
        val files = (1..3).map {
            TrackItem("local:ms:$it", "曲$it", "甲", durationMs = 1000L * it, uri = "content://media/$it", sourceKey = "ms:$it")
        }
        val a = repo.createPlaylist("周末")
        val b = repo.createPlaylist("周末")
        repo.addTracksToPlaylist(a.id, files)
        repo.addTracksToPlaylist(b.id, listOf(files[1]))
        val before = repo.stored()
        repo.db.replaceMediaStoreTracks(listOf(files[0], files[2]))
        assertNull(repo.db.getTrack(files[1].identityKey))
        val json = repo.backup()
        repo.restoreLibrary(json)
        assertEquals(before, repo.stored())
        repo.deletePlaylist(b.id)
        repo.restoreLibrary(json)
        assertEquals(before, repo.stored())
        repo.db.replaceMediaStoreTracks(files)
        assertEquals(files.map { it.uri }, repo.getPlaylistTracks(a.id).map { it.uri })
        assertEquals(listOf("content://media/2"), repo.getPlaylistTracks(b.id).map { it.uri })
    }

    @Test fun aFailureAnywhereLeavesNothingBehind() = runBlocking {
        for (connected in listOf(false, true)) {
            val old = library()
            old.playlist("周末", "早上", 1, "1", "2")
            old.playlist("周末", "晚上", 2, "3")
            val json = old.backup()
            val repo = library()
            val own = repo.playlist("周末", "本机", 0, "5")
            if (connected) repo.connect("one")
            val before = repo.everything()
            val sql = repo.db.writableDatabase
            // Find out how many writes a whole restore takes on an equal library, then fail at several of them.
            val probe = library().also { p -> p.playlist("周末", "本机", 0, "5"); if (connected) p.connect("one") }
            var total = 0
            probe.db.writableDatabase.beforeWrite = { total++ }
            probe.restoreLibrary(json)
            for (at in listOf(1, total / 2, total)) {
                var n = 0
                sql.beforeWrite = { if (++n == at) throw SQLiteException("disk full") }
                val failed = runCatching { repo.cloud.restore(json, libraryOnly) }
                sql.beforeWrite = null
                assertTrue(failed.exceptionOrNull() is CloudSyncFailure)
                assertEquals("第 $at 次写入失败", before, repo.everything())
            }
            repo.restoreLibrary(json)
            assertEquals(3, repo.stored().size)
            assertEquals(listOf("周末", "本机", "0", "5"), repo.stored()[own.id])
        }
    }

    @Test fun aConnectedLibraryGivesEveryBackupPlaylistItsOwnId() = runBlocking {
        val repo = library()
        val a = repo.playlist("周末", "早上", 1, "1")
        val b = repo.playlist("周末", "晚上", 2, "2")
        val json = repo.backup()
        val contents = repo.stored()
        repo.connect("one")
        repo.deletePlaylist(a.id)
        repo.deletePlaylist(b.id)
        repo.restoreLibrary(json)
        val first = repo.stored()
        assertEquals(contents.values.toSet(), first.values.toSet())
        assertTrue("云端见过删除的 ID 不再使用", first.keys.none { it == a.id || it == b.id })
        // Renamed, edited and restored again: still the same playlists.
        val (oneId, otherId) = listOf("早上", "晚上").map { d -> first.entries.single { it.value[1] == d }.key }
        repo.renamePlaylist(oneId, "晚上")
        repo.removeTrackFromPlaylist(otherId, song("2"))
        repo.restoreLibrary(json)
        assertEquals(setOf(oneId, otherId), repo.stored().keys)
        assertEquals(listOf("晚上", "早上", "1", "1"), repo.stored()[oneId])
        assertEquals(listOf("周末", "晚上", "2", "2"), repo.stored()[otherId])
        // One of them goes, only that one gets a new ID.
        repo.deletePlaylist(oneId)
        repo.restoreLibrary(json)
        val last = repo.stored()
        assertTrue(otherId in last && oneId !in last && a.id !in last)
        assertEquals(contents[a.id], (last - otherId).values.single())
        repo.restoreLibrary(json)
        assertEquals(last, repo.stored())
    }

    @Test fun aBackupThatHoldsBothTheOldAndTheNewPlaylistKeepsThemApart() = runBlocking {
        val repo = library()
        val a = repo.playlist("周末", "早上", 1, "1")
        val old = Sync.parseBackupSnapshot(repo.backup())
        repo.connect("one")
        repo.deletePlaylist(a.id)
        repo.restoreLibrary(Sync.serializeBackupSnapshot(old))
        val copy = repo.stored().keys.single()
        repo.addTrackToPlaylist(copy, song("7"))
        val now = Sync.parseBackupSnapshot(repo.backup())
        val both = Sync.serializeBackupSnapshot(old.copy(library = old.library!! + now.library!!.filter { it.id == copy }))
        repo.restoreLibrary(both)
        assertEquals(2, repo.stored().size)
        assertEquals(listOf("周末", "早上", "1", "1", "7"), repo.stored()[copy])
        assertEquals(listOf("周末", "早上", "1", "1"), (repo.stored() - copy).values.single())
        val stable = repo.stored()
        repo.restoreLibrary(both)
        assertEquals(stable, repo.stored())
    }

    private class Cloud {
        val history = mutableListOf<CloudChange>()
        suspend fun sync(repo: CloudyRepository) = repo.syncLibrary(
            CloudDevice("https://cloud.invalid", "t", "l"), CloudSyncScopePrefs(),
            exchange = { _, after, changes ->
                changes.filter { new -> history.none { it.id == new.id } }.forEach(history::add)
                CoreResult(true, history.drop(after.toInt()).take(100).let { ExchangeOutcome(after + it.size, it) })
            },
            exchangeOrder = { _, after, updates -> CoreResult(true, OrderExchange(true, after, emptyList(), updates.size, emptyList())) },
            check = { ops -> CoreResult(true, ops.map { CheckedChange(it, "") }) },
        ) { _, _ -> true }.also { assertTrue(it.error, it.ok) }
    }

    @Test fun aPlaylistDeletedOnAnotherDeviceNeverGetsItsIdBack() = runBlocking {
        val repo = library()
        val cloud = Cloud()
        repo.connect("one")
        val a = repo.playlist("周末", "早上", 1, "1", "2")
        val json = repo.backup()
        cloud.sync(repo)
        cloud.history += CloudChange("far-1", "delete", a.id)
        cloud.sync(repo)
        assertTrue(repo.stored().isEmpty())
        repo.restoreLibrary(json)
        val second = repo.stored().keys.single()
        cloud.sync(repo)
        cloud.history += CloudChange("far-2", "delete", second)
        cloud.sync(repo)
        assertTrue("远端删除照常生效", repo.stored().isEmpty())
        repo.restoreLibrary(json)
        val third = repo.stored().keys.single()
        assertEquals(3, setOf(a.id, second, third).size)
        assertEquals(listOf("周末", "早上", "1", "1", "2"), repo.stored()[third])
        repo.restoreLibrary(json)
        cloud.sync(repo)
        assertEquals(setOf(third), repo.stored().keys)
        assertEquals(listOf(a.id, second), cloud.history.filter { it.kind == "delete" }.map { it.list })
        assertEquals(listOf(a.id, second, third), cloud.history.filter { it.kind == "create" }.map { it.list })
        assertEquals(1, cloud.history.count { it.kind == "add" && it.list == third && it.song?.key == "1" })
    }

    @Test fun startingTheSyncOverKeepsTheLinkToTheBackup() = runBlocking {
        val repo = library()
        val cloud = Cloud()
        repo.connect("one")
        val a = repo.playlist("周末", "早上", 1, "1")
        val json = repo.backup()
        cloud.sync(repo)
        cloud.history += CloudChange("far", "delete", a.id)
        // The phone never saw the deletion as such, so the playlist goes up again under another ID.
        repo.cloud.requestRejoin()
        cloud.sync(repo)
        val moved = repo.stored()
        assertNotEquals(a.id, moved.keys.single())
        repo.restoreLibrary(json)
        assertEquals(moved, repo.stored())
    }

    @Test fun membersDoNotShareRestoredPlaylists() = runBlocking {
        val old = library()
        old.playlist("周末", "早上", 1, "1")
        val json = old.backup()
        val repo = library()
        repo.connect("one")
        repo.restoreLibrary(json)
        val first = repo.stored()
        repo.cloud.resetConnection()
        repo.connect("two")
        repo.restoreLibrary(json)
        val both = repo.stored()
        assertEquals(2, both.size)
        val second = (both - first.keys).keys.single()
        repo.addTrackToPlaylist(second, song("6"))
        assertEquals(first.values.single(), repo.stored().getValue(first.keys.single()))
        repo.restoreLibrary(json)
        assertEquals(both.keys, repo.stored().keys)
        repo.cloud.resetConnection()
        repo.connect("one")
        repo.removeTrackFromPlaylist(first.keys.single(), song("1"))
        repo.restoreLibrary(json)
        assertEquals("回到原成员后仍指向自己的那张", first.values.single(), repo.stored()[first.keys.single()])
        assertEquals(listOf("周末", "早上", "1", "1", "6"), repo.stored()[second])
        assertEquals(both.keys, repo.stored().keys)
    }
}
