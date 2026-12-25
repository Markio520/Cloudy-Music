package com.markio520.cloudymusic.data.local

import android.content.Context
import android.content.ContextWrapper
import com.markio520.cloudymusic.model.importRecord
import com.markio520.cloudymusic.model.planImport
import com.markio520.cloudymusic.model.ImportTrackStatus
import com.markio520.cloudymusic.data.cloud.CloudSyncCoordinator
import com.markio520.cloudymusic.data.cloud.BackupRestoreScope
import com.markio520.cloudymusic.core.PlaylistImportPreview
import com.markio520.cloudymusic.core.PlaylistImportEntry
import com.markio520.cloudymusic.core.ImportsOutcome
import com.markio520.cloudymusic.core.ImportManifest
import com.markio520.cloudymusic.core.BlockedOrder
import com.markio520.cloudymusic.core.CheckedChange
import com.markio520.cloudymusic.core.CloudChange
import com.markio520.cloudymusic.core.CloudDevice
import com.markio520.cloudymusic.core.CloudSong
import com.markio520.cloudymusic.core.CoreResult
import com.markio520.cloudymusic.core.ExchangeOutcome
import com.markio520.cloudymusic.core.OrderExchange
import com.markio520.cloudymusic.core.OrderRecord
import com.markio520.cloudymusic.core.OrderSong
import com.markio520.cloudymusic.core.OrderUpdate
import com.markio520.cloudymusic.data.CloudyRepository
import com.markio520.cloudymusic.data.SyncSummary
import com.markio520.cloudymusic.data.cloud.CloudSyncScopePrefs
import com.markio520.cloudymusic.data.playlistName
import com.markio520.cloudymusic.model.TrackItem
import java.io.File
import kotlinx.coroutines.runBlocking
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.rules.TemporaryFolder

/** Phones that share one cloud, each with its own library on a real SQLite. */
class CloudLibrarySyncTest {
    @get:Rule
    val temp = TemporaryFolder()

    private val opened = mutableListOf<CloudyRepository>()

    private fun phone(name: String): CloudyRepository {
        val root = temp.newFolder(name)
        return CloudyRepository(object : ContextWrapper(null) {
            override fun getDatabasePath(name: String): File = File(root, name)
            override fun getFilesDir(): File = root
            override fun getApplicationContext(): Context = this
        }).also { opened += it }
    }

    @After
    fun close() = opened.forEach { it.db.close() }

    /** Follows the rules of the server: one refused change fails the whole request, IDs count once, replies are paged. */
    private class Cloud(private val page: Int = 100) {
        val history = mutableListOf<CloudChange>()
        private val orders = linkedMapOf<String, Pair<Long, OrderRecord>>()
        private var orderVersion = 0L
        /** Runs after the server took the request and before the reply arrives. */
        var during: suspend () -> Unit = {}
        var orderFails = false

        private fun refused(key: String) = key.any { it in "?#\\" }

        val exchange: suspend (CloudDevice, Long, List<CloudChange>) -> CoreResult<ExchangeOutcome> = { _, after, changes ->
            if (changes.size > 100 || changes.any { refused(it.song?.key.orEmpty()) }) CoreResult(false, error = "请检查本地记录", code = "error")
            else {
                changes.filter { new -> history.none { it.id == new.id } }.forEach(history::add)
                val reply = history.drop(after.toInt()).take(page)
                during.also { during = {} }()
                CoreResult(true, ExchangeOutcome(after + reply.size, reply))
            }
        }
        val check: suspend (List<CloudChange>) -> CoreResult<List<CheckedChange>> = { ops ->
            CoreResult(true, ops.map { CheckedChange(it, if (refused(it.song?.key.orEmpty())) "来源标识含有不支持的字符" else "") })
        }
        val exchangeOrder: suspend (CloudDevice, Long, List<OrderUpdate>) -> CoreResult<OrderExchange> = { _, after, updates ->
            // The core takes as many as fit and sets aside a single one that is too large.
            val used = updates.take(2)
            val tooLarge = used.filter { it.songs.size > 1000 }
            if (orderFails) CoreResult(false, error = "排序失败", code = "error")
            else {
                for (u in used - tooLarge.toSet()) orders[u.list] = ++orderVersion to OrderRecord(u.list, u.songs)
                val news = orders.values.filter { it.first > after }.sortedBy { it.first }
                CoreResult(true, OrderExchange(true, news.lastOrNull()?.first ?: after, news.map { it.second },
                    used.size, tooLarge.map { BlockedOrder(it.id, "歌单太大") }))
            }
        }

        fun order(list: String) = orders[list]?.second?.songs?.map { it.key }
    }

    private val device = CloudDevice("https://cloud.invalid", "t", "l")

    private suspend fun CloudyRepository.sync(cloud: Cloud): CoreResult<SyncSummary> =
        syncLibrary(device, CloudSyncScopePrefs(), cloud.exchange, cloud.exchangeOrder, cloud.check) { _, _ -> true }

    private fun song(key: String, title: String = "歌$key") = TrackItem(identityKey = "src:4:demo:$key", title = title,
        artist = "歌手", durationMs = 1000, sourceId = "demo", sourceKey = key)

    private suspend fun CloudyRepository.liked() = getFavoriteTracks().map { it.sourceKey }

    @Test
    fun oneRefusedSongDoesNotStopTheOthers() = runBlocking {
        val repo = phone("a")
        val cloud = Cloud()
        val bad = song("x?y", "坏的那首")
        repo.setFavoriteBatch(listOf(bad) + List(150) { song("n$it") }, true)
        cloud.history += CloudChange("r", "add", "likes", song = CloudSong("demo", "elsewhere", "别处的歌", "歌手", "", 0))

        val result = repo.sync(cloud)
        assertTrue(result.error, result.ok)
        assertEquals(151, cloud.history.size)
        assertEquals(1, result.data!!.pulled)
        assertTrue(repo.db.getPendingSyncOps().isEmpty())
        assertEquals(listOf("坏的那首" to "来源标识含有不支持的字符"), repo.cloud.blocked())
        assertTrue("被拦下的歌仍在本机", "x?y" in repo.liked())
        assertTrue(repo.sync(cloud).ok)

        // Taking it out again leaves nothing behind and nothing to send.
        repo.toggleFavorite(bad)
        assertTrue(repo.cloud.blocked().isEmpty())
        assertTrue(repo.db.getPendingSyncOps().isEmpty())
    }

    @Test
    fun whatTheUserDoesDuringTheRequestStays() = runBlocking {
        val repo = phone("a")
        val cloud = Cloud()
        val gone = repo.createPlaylist("要删的")
        repo.addTracksToPlaylist(gone.id, listOf(song("1")))
        repo.toggleFavorite(song("2"))
        cloud.during = {
            repo.deletePlaylist(gone.id)
            repo.toggleFavorite(song("2"))
        }
        val result = repo.sync(cloud)
        assertTrue(result.ok)
        assertEquals("自己的改动不算拉取", 0, result.data!!.pulled)
        assertEquals(0, result.data!!.conflicts)
        assertTrue(repo.getPlaylists().isEmpty())
        assertTrue(repo.liked().isEmpty())

        val other = phone("b")
        repo.sync(cloud)
        other.sync(cloud)
        assertTrue(other.getPlaylists().isEmpty())
        assertTrue(other.liked().isEmpty())
    }

    @Test
    fun bothPhonesEndUpWithTheCloudsLastWord() = runBlocking {
        for (page in listOf(100, 1)) {
            val a = phone("a$page")
            val b = phone("b$page")
            val cloud = Cloud(page)
            a.toggleFavorite(song("1"))
            a.toggleFavorite(song("2"))
            a.sync(cloud)
            b.sync(cloud)
            // Song 1: B removes, then A removes and adds again. Song 2: A removes and adds again, then B removes.
            b.toggleFavorite(song("1"))
            b.sync(cloud)
            repeat(2) { a.toggleFavorite(song("1")) }
            repeat(2) { a.toggleFavorite(song("2")) }
            cloud.during = {
                b.sync(cloud)
                b.toggleFavorite(song("2"))
                b.sync(cloud)
            }
            a.sync(cloud)
            b.sync(cloud)
            assertEquals("每页 $page 条", listOf("1"), a.liked())
            assertEquals("每页 $page 条", listOf("1"), b.liked())
        }
    }

    @Test
    fun aReplyThatGotLostIsNotAppliedTwice() = runBlocking {
        val repo = phone("a")
        val cloud = Cloud()
        repo.toggleFavorite(song("1"))
        repo.toggleFavorite(song("2"))
        val lost: suspend (CloudDevice, Long, List<CloudChange>) -> CoreResult<ExchangeOutcome> = { d, after, changes ->
            cloud.exchange(d, after, changes)
            CoreResult(false, error = "网络中断")
        }
        assertFalse(repo.syncLibrary(device, CloudSyncScopePrefs(), lost, cloud.exchangeOrder, cloud.check) { _, _ -> true }.ok)
        repo.toggleFavorite(song("1"))
        assertEquals(0, repo.sync(cloud).data!!.pulled)
        assertEquals(listOf("2"), repo.liked())
        assertEquals(3, cloud.history.size)
    }

    @Test
    fun aSongWithoutAUsableKeyIsRecognizedAfterItsNameChanged() = runBlocking {
        val repo = phone("a")
        val cloud = Cloud()
        val file = TrackItem(identityKey = "/storage/emulated/0/a.mp3", title = "旧名", artist = "歌手",
            uri = "content://a", sourceKey = "file:///storage/emulated/0/a.mp3")
        repo.toggleFavorite(file)
        repo.sync(cloud)
        assertEquals(1, repo.db.getAllTracks().size)
        repo.toggleFavorite(file.copy(title = "新名"))
        repo.sync(cloud)
        assertEquals(cloud.history[0].song!!.key, cloud.history[1].song!!.key)
        assertEquals("remove", cloud.history[1].kind)
        assertTrue(repo.getFavoriteTracks().isEmpty())
    }

    @Test
    fun aPlaylistTooLargeToArrangeDoesNotStopTheOthers() = runBlocking {
        val repo = phone("a")
        val cloud = Cloud()
        val lists = List(5) { repo.createPlaylist("歌单$it") }
        for ((i, list) in lists.withIndex()) {
            val songs = List(if (i == 1) 1001 else 3) { song("$i-$it") }
            repo.addTracksToPlaylist(list.id, songs)
            repo.reorderPlaylistTracks(list.id, songs.map { it.identityKey }.reversed())
        }
        assertTrue(repo.sync(cloud).ok)
        for ((i, list) in lists.withIndex()) {
            assertEquals(if (i == 1) null else listOf("$i-2", "$i-1", "$i-0"), cloud.order(list.id))
        }
        assertTrue(repo.db.pendingOrders().isEmpty())
        assertEquals(listOf("「歌单1」的顺序" to "歌单太大"), repo.cloud.blocked())
    }

    @Test
    fun songsCountAsSyncedWhenOnlyTheirOrderFails() = runBlocking {
        val repo = phone("a")
        val cloud = Cloud().apply { orderFails = true }
        repo.toggleFavorite(song("1"))
        val result = repo.sync(cloud)
        assertFalse(result.ok)
        // With data the sync goes on with recents, queue and offsets.
        assertEquals(1, result.data!!.pushed)
    }

    @Test
    fun theArrangementOfFavoritesTravels() = runBlocking {
        val a = phone("a")
        val b = phone("b")
        val cloud = Cloud()
        for (key in listOf("1", "2", "3")) a.toggleFavorite(song(key))
        assertEquals(listOf("3", "2", "1"), a.liked())
        a.reorderFavorites(listOf("1", "3", "2").map { song(it).identityKey })
        a.sync(cloud)
        assertEquals("云端从旧到新", listOf("2", "3", "1"), cloud.order("likes"))
        b.toggleFavorite(song("new"))
        b.sync(cloud)
        assertEquals(listOf("new", "1", "3", "2"), b.liked())
        a.sync(cloud)
        assertEquals(b.liked(), a.liked())
    }

    @Test
    fun aDownloadIsTheOnlineSongForOtherDevices() = runBlocking {
        val a = phone("a")
        val b = phone("b")
        val cloud = Cloud()
        val download = TrackItem(identityKey = "local:dl:1", title = "歌1", artist = "歌手", uri = "file:///music/1.flac",
            sourceKey = "dl:src:4:demo:1", originSource = "demo", originKey = "1")
        a.toggleFavorite(download)
        a.sync(cloud)
        b.sync(cloud)
        assertEquals(listOf("demo" to "1"), b.getFavoriteTracks().map { it.sourceId to it.sourceKey })

        // Back on the first phone it stays the download, and both copies leave together.
        val list = b.createPlaylist("歌单")
        b.addTracksToPlaylist(list.id, listOf(song("1")))
        b.sync(cloud)
        a.sync(cloud)
        assertEquals(listOf("local:dl:1"), a.getPlaylistTracks(list.id).map { it.identityKey })
        a.toggleFavorite(download)
        a.sync(cloud)
        b.sync(cloud)
        assertTrue(b.liked().isEmpty())
    }

    @Test
    fun aFileOfAnotherPhonePlaysOursWhenThereIsExactlyOneLikeIt() = runBlocking {
        val a = phone("a")
        val b = phone("b")
        val cloud = Cloud()
        fun file(id: Int, title: String, ms: Long) = TrackItem(identityKey = "local:ms:$id", title = title, artist = "歌手",
            durationMs = ms, uri = "content://media/$id", sourceKey = "ms:$id")
        b.db.replaceMediaStoreTracks(listOf(file(11, "晴天", 200_900), file(12, "夜曲", 100_000), file(13, "夜曲", 100_500)))
        for (t in listOf(file(1, "晴天", 200_000), file(2, "夜曲", 100_000), file(3, "稻香", 90_000))) a.toggleFavorite(t)
        a.sync(cloud)
        b.sync(cloud)
        fun uris() = b.db.getFavoriteTracks().associate { it.title to it.uri }
        assertEquals(mapOf("晴天" to "content://media/11", "夜曲" to "", "稻香" to ""), uris())
        // A file that arrives later is found by the next scan.
        b.db.replaceMediaStoreTracks(listOf(file(11, "晴天", 200_900), file(14, "稻香", 90_000)))
        assertEquals("content://media/14", uris()["稻香"])
        assertEquals("云端身份不变", listOf("ms:1", "ms:2", "ms:3").toSet(), b.liked().toSet())
    }

    @Test
    fun namesOfPlaylistsFitTheCloud() {
        assertEquals("歌单", playlistName("  歌单 "))
        val long = playlistName("歌😀".repeat(400))
        assertTrue(long.toByteArray().size in 1015..1024)
        assertFalse(long.toByteArray().toString(Charsets.UTF_8).contains('\uFFFD'))
        assertEquals(long, "歌😀".repeat(400).take(long.length))
    }

    @Test
    fun aBackupBringsBackFavoritesAndPlaylistsAndKeepsWhatIsNew() = runBlocking {
        val old = phone("a")
        listOf("1", "2", "3").forEach { old.toggleFavorite(song(it)) }
        old.reorderFavorites(listOf(song("2"), song("1"), song("3")).map { it.identityKey })
        val list = old.createPlaylist("AC/DC 精选")
        old.addTracksToPlaylist(list.id, listOf(song("4"), song("5")))
        old.reorderPlaylistTracks(list.id, listOf(song("5"), song("4")).map { it.identityKey })
        old.db.updatePlaylistDetails(list.id, "开车听", "", 7)
        val file = CloudSyncCoordinator.saveLocalBackup(old.cloud.filesDir, old.cloud.snapshot(library = true))
        val saved = CloudSyncCoordinator.parseBackupSnapshot(file.readText())
        assertEquals(3 to 1, saved.favoritesCount to saved.playlistsCount)

        val fresh = phone("b")
        val everything = BackupRestoreScope()
        fresh.cloud.restore(file.readText(), everything)
        assertEquals(listOf("2", "1", "3"), fresh.liked())
        val back = fresh.getPlaylists().single()
        assertEquals(listOf(list.id, "AC/DC 精选", "开车听", 7L), listOf(back.id, back.name, back.description, back.pinnedAt))
        assertEquals(listOf("5", "4"), fresh.getPlaylistTracks(list.id).map { it.sourceKey })
        assertEquals(saved.library, fresh.cloud.snapshot(library = true).library)

        // What came after the backup stays, and restoring twice changes nothing.
        fresh.toggleFavorite(song("1"))
        fresh.toggleFavorite(song("9"))
        fresh.addTrackToPlaylist(list.id, song("8"))
        repeat(2) { fresh.cloud.restore(file.readText(), everything) }
        assertEquals(listOf("9", "2", "3", "1"), fresh.liked())
        assertEquals(setOf("5", "4", "8"), fresh.getPlaylistTracks(list.id).map { it.sourceKey }.toSet())

        // The other phones get what came back.
        val cloud = Cloud()
        fresh.sync(cloud)
        val other = phone("c")
        other.sync(cloud)
        assertEquals(fresh.liked(), other.liked())
    }

    @Test
    fun importedRowsFromAnotherDeviceKeepWhatWasDoneHere() = runBlocking {
        val repo = phone("a")
        val rows = List(3) { PlaylistImportEntry(it + 1, "歌$it", listOf("甲", "乙"), "专辑", 1000L, "", "") }
        val plan = PlaylistImportPreview("歌单", "txt", rows, 0, 0, emptyList()).planImport(emptyList(), emptyList())
        val playlist = repo.commitPlaylistImport("歌单", plan) { plan.importRecord(it.id, null, "歌单", 1L) }
        fun record() = repo.db.loadImportRecords().records.getValue(playlist.id)
        // The user picks a song for the second row.
        val picked = song("picked")
        repo.addTrackToPlaylist(playlist.id, picked)
        repo.db.saveImportRecord(record().let { r ->
            r.copy(items = r.items.mapIndexed { i, item ->
                if (i == 1) item.copy(status = ImportTrackStatus.MATCHED, matchedIdentityKey = picked.identityKey, locked = true) else item
            })
        })
        var sent: ImportManifest? = null
        var reply = ImportsOutcome(emptyMap(), mapOf(playlist.id to (1L to "h1")), "", """{"after":4}""")
        suspend fun sync() = repo.syncImports(device, CloudSyncScopePrefs(), { _, ids, lists, _ ->
            assertEquals(listOf(playlist.id), ids)
            sent = lists[playlist.id]
            CoreResult(true, reply)
        }) { _, _ -> true }
        assertFalse(sync())
        assertEquals(rows, sent!!.entries)
        assertEquals(1L to "h1", record().syncRev to record().syncHash)

        // A computer put a new row on top and dropped the last one.
        val next = listOf(PlaylistImportEntry(1, "新歌", listOf("丙"), "", 0, "src", "new")) + rows.take(2)
        reply = ImportsOutcome(mapOf(playlist.id to ImportManifest("csv", "netease", "77", 2, "h2", next)), emptyMap(), "", "")
        assertTrue(sync())
        val now = record()
        assertEquals(listOf("新歌", "歌0", "歌1"), now.items.map { it.rawTitle })
        assertEquals(listOf(false, false, true), now.items.map { it.locked })
        assertEquals(picked.identityKey, now.items[2].matchedIdentityKey)
        assertEquals(listOf<Any>("netease", "77", 2L, "h2", 1, 2),
            listOf(now.platform, now.originId, now.syncRev, now.syncHash, now.matchedCount, now.pendingCount))
        reply = ImportsOutcome(emptyMap(), emptyMap(), "", "")
        sync()
        assertEquals(next.map { it.copy(pos = 0) }, sent!!.entries.map { it.copy(pos = 0) })
        // The songs themselves are not the business of this list.
        assertEquals(4, repo.getPlaylistTracks(playlist.id).size)
    }
}
