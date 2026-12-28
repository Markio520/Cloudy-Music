package com.markio520.cloudymusic.data.local

import android.content.Context
import android.content.ContextWrapper
import android.database.sqlite.SQLiteException
import com.markio520.cloudymusic.data.CloudyRepository
import com.markio520.cloudymusic.model.AccentPreset
import com.markio520.cloudymusic.model.PlayMode
import com.markio520.cloudymusic.model.PlayerStageStyle
import com.markio520.cloudymusic.model.PlaylistSort
import com.markio520.cloudymusic.model.TapSongMode
import com.markio520.cloudymusic.model.TrackItem
import java.io.File
import kotlinx.coroutines.runBlocking
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.rules.TemporaryFolder

class PolishReviewLibraryTest {
    @get:Rule val temp = TemporaryFolder()

    private fun withLibrary(block: suspend (CloudyRepository) -> Unit) = runBlocking {
        val context = object : ContextWrapper(null) {
            override fun getDatabasePath(name: String): File = File(temp.root, name)
            override fun getFilesDir(): File = temp.root
            override fun getApplicationContext(): Context = this
        }
        val repo = CloudyRepository(context)
        try {
            block(repo)
        } finally {
            repo.db.close()
        }
    }

    private fun interruptSecondWrite(repo: CloudyRepository, save: () -> Unit) {
        var writes = 0
        repo.db.writableDatabase.beforeWrite = { sql ->
            if ("kv_state" in sql && ++writes == 2) throw SQLiteException("fixture: disk full")
        }
        try {
            val failed = runCatching(save)
            assertTrue(failed.exceptionOrNull() is SQLiteException)
        } finally {
            repo.db.writableDatabase.beforeWrite = null
        }
    }

    @Test
    fun interruptedAccentChangeKeepsPresetAndLastCustomColour() = withLibrary { repo ->
        repo.setCustomAccent(0xff123456L)
        repo.setAccentPreset(AccentPreset.TEAL)
        interruptSecondWrite(repo) { repo.selectCustomAccent(0xff654321L) }
        assertEquals(AccentPreset.TEAL, repo.getAccentPreset())
        assertEquals(0xff123456L, repo.getCustomAccent())
        repo.selectCustomAccent(0xff654321L)
        assertEquals(AccentPreset.CUSTOM, repo.getAccentPreset())
        assertEquals(0xff654321L, repo.getCustomAccent())
    }

    @Test
    fun interruptedManualSortKeepsBothPartsOfThePreviousArrangement() = withLibrary { repo ->
        val old = listOf("a", "b")
        repo.savePlaylistArrangement(PlaylistSort.NAME, old)
        interruptSecondWrite(repo) { repo.savePlaylistArrangement(PlaylistSort.MANUAL, old.reversed()) }
        assertEquals(PlaylistSort.NAME to old, repo.loadPlaylistArrangement())
        repo.savePlaylistArrangement(PlaylistSort.MANUAL, old.reversed())
        assertEquals(PlaylistSort.MANUAL to old.reversed(), repo.loadPlaylistArrangement())
    }

    @Test
    fun playbackSettingsSurviveClosingTheLibrary() {
        withLibrary { repo ->
            repo.setPlayerStageStyle(PlayerStageStyle.LYRICS)
            repo.setTapSongMode(TapSongMode.INSERT)
            repo.setSwipeToSkip(false)
            repo.setSourceFailover(false)
        }
        withLibrary { repo ->
            assertEquals(PlayerStageStyle.LYRICS, repo.getPlayerStageStyle())
            assertEquals(TapSongMode.INSERT, repo.getTapSongMode())
            assertEquals(false, repo.getSwipeToSkip())
            assertEquals(false, repo.getSourceFailover())
        }
    }

    @Test
    fun movingOneRowLeavesItsUnselectedDownloadInTheSourcePlaylist() = withLibrary { repo ->
        val source = repo.createPlaylist("来源")
        val target = repo.createPlaylist("目标")
        val online = TrackItem("src:4:demo:a", "同名", "歌手", sourceId = "demo", sourceKey = "a")
        val download = TrackItem(
            "local:dl:fixture", online.title, online.artist, uri = "content://fixture/download",
            sourceKey = "dl:src:4:demo:a", originSource = "demo", originKey = "a",
        )
        repo.addTracksToPlaylist(source.id, listOf(online, download))
        suspend fun keys(id: String) = repo.getPlaylistTracks(id).map { it.identityKey }
        assertEquals(listOf(online.identityKey, download.identityKey), keys(source.id))
        assertEquals(1, repo.transferPlaylist(source.id, target.id, move = listOf(online)))
        assertEquals(listOf(online.identityKey), keys(target.id))
        assertEquals(listOf(download.identityKey), keys(source.id))
        fun deletes() = repo.db.getPendingSyncOps().count { it.list == source.id && it.kind == "remove" }
        assertEquals(0, deletes())
        repo.removeTrackFromPlaylist(source.id, download)
        assertEquals(1, deletes())
    }

    @Test
    fun repeatedRemoveAndMissingSelectionsDoNotQueueMoreCloudDeletes() = withLibrary { repo ->
        val playlist = repo.createPlaylist("自建")
        val tracks = listOf("a", "b", "c").map {
            TrackItem("src:4:demo:$it", "同名", "歌手", sourceId = "demo", sourceKey = it)
        }
        repo.addTracksToPlaylist(playlist.id, tracks.take(2))
        repo.removeTrackFromPlaylist(playlist.id, tracks.first())
        val first = repo.db.getPendingSyncOps()
        assertEquals(listOf("a"), first.filter { it.kind == "remove" }.map { it.song?.key })
        repo.removeTracksFromPlaylist(playlist.id, listOf(tracks.first(), tracks.last()))
        assertEquals(first, repo.db.getPendingSyncOps())
        assertEquals(listOf(tracks[1].identityKey), repo.getPlaylistTracks(playlist.id).map { it.identityKey })
    }

    @Test
    fun savedModeAndPositionFollowOnlyTheSelectedOccurrenceAcrossMissingFiles() = withLibrary { repo ->
        repo.db.upsertTracks(listOf("a", "b").map { TrackItem(it, "同名", "歌手", uri = "content://fixture/$it") })
        for (mode in PlayMode.entries) {
            repo.savePlaybackSnapshot(listOf("gone", "a", "b", "a"), 3, 42000L, mode)
            val saved = repo.loadPlaybackSnapshot(requireSavedSelection = true)!!
            assertEquals(listOf("a", "b", "a"), saved.queue.map { it.identityKey })
            assertEquals(2, saved.index)
            assertEquals(42000L, saved.positionMs)
            assertEquals(mode, saved.playMode)
        }
        repo.db.removeTracks(listOf("a"))
        assertNull(repo.loadPlaybackSnapshot(requireSavedSelection = true))
        val fallback = repo.loadPlaybackSnapshot()!!
        assertEquals(listOf("b"), fallback.queue.map { it.identityKey })
        assertEquals(0L, fallback.positionMs)
    }
}
