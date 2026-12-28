package com.markio520.cloudymusic.data.local

import android.content.Context
import android.content.ContextWrapper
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

/** 独立复核 R01、R02 的反例。只看数据库实际行。 */
class ReviewAbTest {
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

    private suspend fun CloudyRepository.undo(id: String, change: CloudyRepository.PlaylistRemoval) =
        undoPlaylistRemoval(id, change.removed) { now -> restoreRemovedOrder(now, change.before, change.removed.map { it.identityKey }) }

    /** 连接时恢复过，退出私人云，再恢复同一份备份。 */
    @Test fun restoringAgainAfterDisconnectingDoesNotDoubleThePlaylists() = runBlocking {
        val old = library()
        old.list("1", "2")
        old.list("3")
        val json = old.backup()
        val repo = library()
        repo.connect("one")
        repo.restoreLibrary(json)
        val first = repo.lists()
        repo.cloud.resetConnection()
        repo.restoreLibrary(json)
        assertEquals("退出后再次恢复", first, repo.lists())
    }

    /** 交替恢复新旧两份备份，歌单数不增长。 */
    @Test fun alternatingAnOldAndANewBackupIsStable() = runBlocking {
        val repo = library()
        val a = repo.list("1")
        val c = repo.list("2")
        val b1 = repo.backup()
        repo.connect("one")
        repo.deletePlaylist(a); repo.deletePlaylist(c)
        repo.restoreLibrary(b1)
        val b2 = repo.backup()
        repo.deletePlaylist(repo.lists().entries.single { it.value == listOf("1") }.key)
        repo.restoreLibrary(b2)
        val stable = repo.lists()
        assertEquals(2, stable.size)
        repeat(2) {
            repo.restoreLibrary(b1); assertEquals("旧备份", stable, repo.lists())
            repo.restoreLibrary(b2); assertEquals("新备份", stable, repo.lists())
        }
    }

    /** 恢复换过一次 ID，重新同步又换一次，最早的备份仍找得到。 */
    @Test fun aRestoredIdThatChangesAgainWhileRejoiningIsStillFound() = runBlocking {
        val old = library()
        old.list("1")
        val json = old.backup()
        val repo = library()
        val history = mutableListOf<CloudChange>()
        suspend fun sync() = repo.syncLibrary(
            CloudDevice("https://cloud.invalid", "t", "l"), CloudSyncScopePrefs(),
            exchange = { _, after, changes ->
                changes.filter { new -> history.none { it.id == new.id } }.forEach(history::add)
                CoreResult(true, history.drop(after.toInt()).take(100).let { ExchangeOutcome(after + it.size, it) })
            },
            exchangeOrder = { _, after, updates -> CoreResult(true, OrderExchange(true, after, emptyList(), updates.size, emptyList())) },
            check = { ops -> CoreResult(true, ops.map { CheckedChange(it, "") }) },
        ) { _, _ -> true }.also { assertTrue(it.error, it.ok) }
        repo.connect("one")
        repo.restoreLibrary(json)
        sync()
        history += CloudChange("far", "delete", repo.lists().keys.single())
        repo.cloud.requestRejoin()
        sync()
        val moved = repo.lists()
        repo.restoreLibrary(json)
        assertEquals(moved, repo.lists())
    }

    private fun download(uri: String, title: String) = TrackItem(
        "local:dl:7", title, "歌手", "专辑", 1000, uri, "file:///cover/$title", sourceKey = "dl:7", format = "FLAC", lyricsText = "词$title", addedAt = 5,
    )

    /** 另一张歌单里还留着它；移出曲库后，隐藏记录里是新地址，撤销拿的是旧地址。 */
    @Test fun undoOfAHiddenDownloadKeepsTheNewerHiddenRecord() = runBlocking {
        val repo = library()
        val id = repo.createPlaylist("一").id
        val other = repo.createPlaylist("二").id
        repo.db.upsertTracks(listOf(download("file:///old.flac", "Old")))
        for (list in listOf(id, other)) repo.addTracksToPlaylist(list, listOf(repo.db.getTrack("local:dl:7")!!))
        val change = repo.removeTracksFromPlaylist(id, listOf(repo.db.getTrack("local:dl:7")!!))
        repo.db.upsertTracks(listOf(download("file:///new.flac", "New")))
        repo.db.removeTracks(listOf("local:dl:7"))
        assertNull(repo.db.getTrack("local:dl:7"))
        assertEquals("New", repo.db.hiddenTrack("local:dl:7")!!.title)
        repo.undo(id, change)
        val row = repo.db.getTrack("local:dl:7")!!
        assertEquals("New file:///new.flac 词New", "${row.title} ${row.uri} ${row.lyricsText}")
    }

    /** 借用本机文件的歌：移除、移出曲库、撤销，不把借来的封面歌词写成自己的。 */
    @Test fun undoOfABorrowedFileDoesNotStoreWhatWasBorrowed() = borrowed(shown = false)

    /** 同上，但传入页面上显示的行，界面实际就是这样调用的。 */
    @Test fun undoOfABorrowedFileFromThePageDoesNotStoreWhatWasBorrowed() = borrowed(shown = true)

    private fun borrowed(shown: Boolean) = runBlocking {
        val repo = library()
        val file = TrackItem("local:ms:1", "曲", "甲", durationMs = 1000, uri = "content://media/1", coverUri = "content://cover/1",
            sourceKey = "ms:1", format = "MP3", lyricsText = "本机歌词", addedAt = 5)
        val foreign = TrackItem("src:5:local:ms:77", "曲", "甲", durationMs = 1000, sourceKey = "ms:77", addedAt = 5)
        repo.db.upsertTracks(listOf(file, foreign))
        repo.db.linkForeignSongs()
        val id = repo.createPlaylist("一").id
        repo.addTracksToPlaylist(id, listOf(foreign))
        val change = repo.removeTracksFromPlaylist(id, if (shown) repo.getPlaylistTracks(id) else listOf(foreign))
        repo.db.removeTracks(listOf(foreign.identityKey))
        repo.undo(id, change)
        val stored = repo.db.readableDatabase.rawQuery("SELECT uri, cover_uri, lyrics_text FROM tracks WHERE identity_key = 'src:5:local:ms:77'", null)
            .use { it.moveToFirst(); listOf(it.getString(0), it.getString(1), it.getString(2)) }
        assertEquals(listOf("", "", ""), stored)
    }
}
