package com.markio520.cloudymusic.data.local

import android.content.Context
import android.content.ContextWrapper
import android.database.sqlite.SQLiteException
import com.markio520.cloudymusic.core.CloudSong
import com.markio520.cloudymusic.data.CloudyRepository
import com.markio520.cloudymusic.model.PlaylistRemoveUndo
import com.markio520.cloudymusic.model.TrackItem
import com.markio520.cloudymusic.model.restoreRemovedOrder
import com.markio520.cloudymusic.model.restoreRemovedTrackOrder
import java.io.File
import kotlinx.coroutines.runBlocking
import org.junit.Assert.*
import org.junit.Rule
import org.junit.Test
import org.junit.rules.TemporaryFolder

/** R02: putting a song into a list never replaces the library's newer record of it. Checks the stored rows. */
class PlaylistLatestTrackTest {
    @get:Rule val temp = TemporaryFolder()

    private fun withLibrary(block: suspend (CloudyRepository) -> Unit) = runBlocking {
        val root = temp.newFolder()
        val repo = CloudyRepository(object : ContextWrapper(null) {
            override fun getDatabasePath(name: String) = File(root, name)
            override fun getFilesDir() = root
            override fun getApplicationContext(): Context = this
        })
        try { block(repo) } finally { repo.db.close() }
    }

    private fun file(n: Int) = TrackItem(
        "local:ms:$n", "Old $n", "旧歌手", "旧专辑", 1000L * n, "content://media/old$n", "content://cover/old$n",
        sourceKey = "ms:$n", format = "MP3", bitrateKbps = 128, sampleRateHz = 44100, lyricsText = "旧歌词$n", addedAt = 5, scanRoot = "old",
    )

    /** What a scan finds later. Only system library addresses are replaced by a scan, see the relocated song below. */
    private fun TrackItem.rescanned() = copy(
        title = title.replace("Old", "New"), artist = "新歌手", album = "新专辑", durationMs = durationMs + 9,
        uri = uri.replace("old", "new"), coverUri = coverUri.replace("old", "new"), format = "FLAC", bitrateKbps = 900,
        sampleRateHz = 96000, lyricsText = lyricsText.replace("旧", "新"), scanRoot = "new", startMs = 3, endMs = 700,
        originSource = "demo", originKey = "origin-$identityKey",
    )

    private fun CloudyRepository.rows(sql: String): List<List<String>> = db.readableDatabase.rawQuery(sql, null).use { c ->
        val columns = sql.substringAfter("SELECT ").substringBefore(" FROM").count { it == ',' } + 1
        buildList { while (c.moveToNext()) add(List(columns) { c.getString(it).orEmpty() }) }
    }

    /** The whole track row as it is stored, without files filled in from another row. */
    private fun CloudyRepository.row(key: String) = rows(
        "SELECT title, artist, album, duration_ms, uri, cover_uri, source_id, source_key, format, bitrate_kbps, sample_rate_hz," +
            " lyrics_text, raw_source_json, added_at, scan_root, start_ms, end_ms, unsupported, origin_source, origin_key" +
            " FROM tracks WHERE identity_key = '$key'",
    ).singleOrNull()

    private fun TrackItem.stored() = listOf(
        title, artist, album, durationMs, uri, coverUri, sourceId, sourceKey, format, bitrateKbps, sampleRateHz,
        lyricsText, rawSourceJson, addedAt, scanRoot, startMs, endMs, if (unsupported) 1 else 0, originSource, originKey,
    ).map { it.toString() }

    private fun CloudyRepository.members(id: String) =
        rows("SELECT identity_key FROM playlist_tracks WHERE playlist_id = '$id' ORDER BY position").map { it[0].substringAfterLast(':').toInt() }

    private fun CloudyRepository.ops(list: String) = db.getPendingSyncOps().filter { it.list == list && it.kind != "create" }

    private fun CloudyRepository.everything() = listOf(
        "SELECT id, name, updated_at FROM playlists ORDER BY id",
        "SELECT playlist_id, identity_key, position, added_at FROM playlist_tracks ORDER BY playlist_id, position",
        "SELECT identity_key, title, uri, cover_uri, lyrics_text FROM tracks ORDER BY identity_key",
        "SELECT identity_key, record FROM hidden_tracks ORDER BY identity_key",
        "SELECT identity_key, position FROM favorites ORDER BY position",
        "SELECT op_id, kind, list_id, song_key, song_title FROM sync_pending_ops ORDER BY rowid",
        "SELECT source, song_key, identity_key FROM cloud_keys ORDER BY source, song_key",
        "SELECT k, v FROM kv_state ORDER BY k",
    ).map { rows(it) }

    private fun CloudyRepository.rescan(vararg n: Int) {
        db.replaceMediaStoreTracks(n.map { file(it).rescanned() })
        for (i in n) assertEquals("扫描已写入新资料", file(i).rescanned().stored(), row("local:ms:$i"))
    }

    private suspend fun CloudyRepository.filled(vararg n: Int): String {
        val list = createPlaylist("列表")
        db.upsertTracks(n.map(::file))
        addTracksToPlaylist(list.id, n.map(::file))
        db.clearPendingSyncOps(db.getPendingSyncOps().map { it.id })
        return list.id
    }

    /** What the page does for 「撤销」 of a batch. */
    private suspend fun CloudyRepository.undo(id: String, change: CloudyRepository.PlaylistRemoval) =
        undoPlaylistRemoval(id, change.removed) { now -> restoreRemovedOrder(now, change.before, change.removed.map { it.identityKey }) }

    /** What the page does for 「撤销」 of a single song. */
    private suspend fun CloudyRepository.undoSingle(id: String, change: CloudyRepository.PlaylistRemoval) {
        val song = change.removed.single()
        val at = change.before.indexOf(song.identityKey)
        val undo = PlaylistRemoveUndo(id, song, at, change.before.getOrNull(at - 1), change.before.getOrNull(at + 1))
        undoPlaylistRemoval(id, listOf(song)) { now -> restoreRemovedTrackOrder(now, undo) }
    }

    @Test fun undoingABatchAfterARescanKeepsTheNewRecord() = withLibrary { repo ->
        val id = repo.filled(1, 2, 3, 4)
        val change = repo.removeTracksFromPlaylist(id, listOf(file(2), file(3)))
        repo.rescan(1, 2, 3, 4)
        repo.undo(id, change)
        for (n in 1..4) assertEquals(file(n).rescanned().stored(), repo.row("local:ms:$n"))
        assertEquals(listOf(1, 2, 3, 4), repo.members(id))
        assertEquals(listOf("remove", "remove", "add", "add"), repo.ops(id).map { it.kind })
        assertEquals("同步操作用最新资料", file(2).rescanned().let { CloudSong("demo", it.originKey, it.title, it.artist, it.album, it.durationMs) },
            repo.ops(id)[2].song)
        assertTrue(id in repo.db.pendingOrders())
    }

    @Test fun undoingOneSongAfterRelocatingItKeepsTheNewFile() = withLibrary { repo ->
        val id = repo.filled(1, 2, 3)
        val change = repo.removeTrackFromPlaylist(id, file(2))
        repo.db.updateTrackUri("local:ms:2", "file:///fixture/relocated")
        repo.db.updateTrackLyrics("local:ms:2", "改过的歌词")
        // A scan leaves a relocated song alone, so must the undo.
        repo.db.replaceMediaStoreTracks(listOf(file(1), file(2), file(3)))
        repo.undoSingle(id, change)
        assertEquals(file(2).copy(uri = "file:///fixture/relocated", lyricsText = "改过的歌词").stored(), repo.row("local:ms:2"))
        assertEquals(listOf(1, 2, 3), repo.members(id))
        assertEquals(listOf("remove", "add"), repo.ops(id).map { it.kind })
    }

    @Test fun anOldSelectionAddedToAnotherPlaylistKeepsTheNewRecord() = withLibrary { repo ->
        val source = repo.filled(1, 2, 3)
        val target = repo.createPlaylist("另一张").id
        val selection = repo.getPlaylistTracks(source)
        repo.rescan(1, 2, 3)
        assertEquals(3 to 0, repo.addTracksToPlaylist(target, selection))
        assertEquals(0 to 3, repo.addTracksToPlaylist(target, selection))
        repo.addTrackToPlaylist(repo.createPlaylist("单曲").id, selection[0])
        repo.createPopulatedPlaylist("新建", selection)
        for (n in 1..3) assertEquals(file(n).rescanned().stored(), repo.row("local:ms:$n"))
        assertEquals(listOf(1, 2, 3), repo.members(target))
        assertEquals((1..3).map { "add" to "New $it" }, repo.ops(target).map { it.kind to it.song?.title })
    }

    @Test fun likingFromAnOldListKeepsTheNewRecord() = withLibrary { repo ->
        val id = repo.filled(1, 2)
        val selection = repo.getPlaylistTracks(id)
        repo.rescan(1, 2)
        assertEquals(1, repo.setFavoriteBatch(selection.take(1), true))
        assertTrue(repo.toggleFavorite(selection[1]))
        for (n in 1..2) assertEquals(file(n).rescanned().stored(), repo.row("local:ms:$n"))
        assertEquals(listOf(listOf("local:ms:2"), listOf("local:ms:1")), repo.rows("SELECT identity_key FROM favorites ORDER BY position"))
        assertEquals(listOf("New 1", "New 2"), repo.ops("likes").map { it.song?.title })
    }

    @Test fun repeatedUndoChangesNothing() = withLibrary { repo ->
        val id = repo.filled(1, 2, 3)
        val change = repo.removeTrackFromPlaylist(id, file(2))
        repo.rescan(1, 2, 3)
        repo.undoSingle(id, change)
        val before = repo.everything()
        repo.undoSingle(id, change)
        repo.undo(id, change)
        assertEquals(before, repo.everything())
        assertEquals(file(2).rescanned().stored(), repo.row("local:ms:2"))
    }

    @Test fun aSongAddedAgainByHandStaysWhereItIs() = withLibrary { repo ->
        val id = repo.filled(1, 2, 3, 4)
        val change = repo.removeTracksFromPlaylist(id, listOf(file(1), file(3)))
        repo.rescan(1, 2, 3, 4)
        repo.addTrackToPlaylist(id, file(1))
        assertEquals(listOf(2, 4, 1), repo.members(id))
        repo.undo(id, change)
        assertEquals(listOf(2, 3, 4, 1), repo.members(id))
        for (n in listOf(1, 3)) assertEquals(file(n).rescanned().stored(), repo.row("local:ms:$n"))
        assertEquals(2, repo.ops(id).count { it.kind == "add" })
    }

    @Test fun undoAfterMovingToAnotherPlaylistRestoresTheSourceOnly() = withLibrary { repo ->
        val id = repo.filled(1, 2, 3)
        val target = repo.createPlaylist("另一张").id
        val selection = listOf(file(2))
        repo.rescan(1, 2, 3)
        assertEquals(1, repo.transferPlaylist(id, target, move = selection))
        assertEquals(listOf(1, 3) to listOf(2), repo.members(id) to repo.members(target))
        assertEquals(file(2).rescanned().stored(), repo.row("local:ms:2"))
        // Removed here, added there from the old selection, then taken back.
        val change = repo.removeTracksFromPlaylist(id, listOf(file(3)))
        repo.addTracksToPlaylist(target, listOf(file(3)))
        repo.undo(id, change)
        assertEquals(listOf(1, 3) to listOf(2, 3), repo.members(id) to repo.members(target))
        assertEquals(file(3).rescanned().stored(), repo.row("local:ms:3"))
        assertEquals(listOf("remove", "remove", "add"), repo.ops(id).map { it.kind })
        assertEquals(listOf("add", "add"), repo.ops(target).map { it.kind })
    }

    @Test fun aDeletedPlaylistRefusesUndoAndAddWithoutAnyChange() = withLibrary { repo ->
        val id = repo.filled(1, 2)
        val change = repo.removeTracksFromPlaylist(id, listOf(file(2)))
        repo.rescan(1, 2)
        repo.deletePlaylist(id)
        val before = repo.everything()
        assertTrue(runCatching { repo.undo(id, change) }.isFailure)
        assertTrue(runCatching { repo.addTracksToPlaylist(id, change.removed + file(9)) }.isFailure)
        assertEquals(before, repo.everything())
    }

    @Test fun aFailedWriteLeavesEverythingAsItWas() = withLibrary { repo ->
        val id = repo.filled(1, 2, 3)
        val target = repo.createPlaylist("另一张").id
        val change = repo.removeTracksFromPlaylist(id, listOf(file(1), file(3)))
        repo.rescan(1, 2, 3)
        val before = repo.everything()
        for (trigger in listOf("playlist_tracks", "sync_pending_ops")) {
            repo.db.writableDatabase.execSQL("CREATE TEMP TRIGGER refuse BEFORE INSERT ON main.$trigger BEGIN SELECT RAISE(IGNORE); END")
            assertTrue(runCatching { repo.undo(id, change) }.isFailure)
            assertTrue(runCatching { repo.addTracksToPlaylist(target, change.removed) }.isFailure)
            repo.db.writableDatabase.execSQL("DROP TRIGGER refuse")
            assertEquals(trigger, before, repo.everything())
        }
        repo.db.writableDatabase.beforeWrite = { if ("pending_order" in it) throw SQLiteException("disk full") }
        assertTrue(runCatching { repo.undo(id, change) }.isFailure)
        repo.db.writableDatabase.beforeWrite = null
        assertEquals(before, repo.everything())
        repo.undo(id, change)
        assertEquals(listOf(1, 2, 3), repo.members(id))
        for (n in 1..3) assertEquals(file(n).rescanned().stored(), repo.row("local:ms:$n"))
    }

    @Test fun aSongThatLeftTheLibraryComesBackWithTheUndo() = withLibrary { repo ->
        val id = repo.filled(1, 2)
        val other = repo.createPlaylist("另一张").id
        repo.addTracksToPlaylist(other, listOf(file(2)))
        val change = repo.removeTracksFromPlaylist(id, listOf(file(1), file(2)))
        repo.db.removeTracks(listOf("local:ms:1", "local:ms:2"))
        // 1 is gone altogether, 2 is hidden and still belongs to the other playlist.
        assertEquals(listOf(listOf("local:ms:2")), repo.rows("SELECT identity_key FROM hidden_tracks"))
        repo.undo(id, change)
        assertEquals(listOf(1, 2), repo.members(id))
        assertEquals(listOf(2), repo.members(other))
        for (n in 1..2) assertEquals(file(n).stored(), repo.row("local:ms:$n"))
        assertTrue(repo.rows("SELECT identity_key FROM hidden_tracks").isEmpty())
    }

    @Test fun theUndoOfAnOldSelectionRemembersTheRecordAtRemoval() = withLibrary { repo ->
        val id = repo.filled(1, 2)
        val selection = repo.getPlaylistTracks(id).take(1)
        repo.rescan(1, 2)
        val change = repo.removeTracksFromPlaylist(id, selection)
        repo.db.removeTracks(listOf("local:ms:1"))
        assertNull(repo.row("local:ms:1"))
        repo.undo(id, change)
        assertEquals(file(1).rescanned().stored(), repo.row("local:ms:1"))
        assertEquals(listOf(1, 2), repo.members(id))
    }

    @Test fun aRecordWithoutASourceIsCompletedBySearchResults() = withLibrary { repo ->
        val list = repo.createPlaylist("列表").id
        // What another device sends: no source data, cover or lyrics.
        repo.db.upsertTracks(listOf(TrackItem("src:4:demo:a", "云端标题", "歌手", sourceId = "demo", sourceKey = "a", addedAt = 5)))
        val found = TrackItem("src:4:demo:a", "搜索标题", "歌手", "专辑", 2000, coverUri = "https://cover.invalid/a",
            sourceId = "demo", sourceKey = "a", rawSourceJson = "{}", format = "FLAC", bitrateKbps = 900, lyricsText = "词", addedAt = 9)
        assertTrue(repo.addTrackToPlaylist(list, found))
        assertEquals(found.copy(title = "云端标题", addedAt = 5).stored(), repo.row(found.identityKey))
        assertTrue(repo.getPlaylistTracks(list).single().playable)
    }

    @Test fun aSongThatPlaysAnotherRowsFileKeepsItsOwnRecord() = withLibrary { repo ->
        val list = repo.createPlaylist("列表").id
        val foreign = TrackItem("src:5:local:ms:77", "Old 1", "旧歌手", durationMs = 1000, sourceKey = "ms:77", addedAt = 5)
        repo.db.upsertTracks(listOf(foreign, file(1)))
        repo.db.linkForeignSongs()
        val shown = repo.db.getTrack(foreign.identityKey)!!
        assertEquals("content://media/old1", shown.uri)
        repo.addTracksToPlaylist(list, listOf(shown))
        assertEquals("借用的地址、封面和歌词不写进自己的记录", foreign.stored(), repo.row(foreign.identityKey))
        assertEquals("content://media/old1", repo.getPlaylistTracks(list).single().uri)
    }
}
