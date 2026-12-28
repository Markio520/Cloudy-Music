package com.markio520.cloudymusic.ui

import android.app.Application
import com.markio520.cloudymusic.data.CloudyRepository
import com.markio520.cloudymusic.model.TrackItem
import kotlinx.coroutines.runBlocking
import org.junit.Assert.*
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.RuntimeEnvironment
import org.robolectric.annotation.Config

@RunWith(RobolectricTestRunner::class)
@Config(sdk = [35], application = Application::class)
class PolishMainLibraryRestoreTest {
    @Test fun undoCannotRollBackARescanOrReimportWithTheSameIdentity() = runBlocking {
        val repo = CloudyRepository(RuntimeEnvironment.getApplication())
        val db = repo.db
        try {
            val tracks = List(3) { TrackItem("local:ms:$it", "原行 $it", "样本", uri = "content://old/$it", addedAt = it.toLong()) }
            val keys = tracks.map { it.identityKey }
            val list = repo.createPlaylist("合成歌单")
            repo.addTracksToPlaylist(list.id, tracks)
            repo.toggleFavorite(tracks.last())
            val pending = db.getPendingSyncOps()
            db.writableDatabase.execSQL(
                "CREATE TRIGGER fail_hide BEFORE DELETE ON tracks WHEN OLD.identity_key='local:ms:1' BEGIN SELECT RAISE(ABORT,'fixture'); END",
            )
            assertTrue(runCatching { repo.takeFromLibrary(keys) }.isFailure)
            assertEquals(keys, db.getTracks(keys).map { it.identityKey })
            db.writableDatabase.execSQL("DROP TRIGGER fail_hide")
            val removed = repo.takeFromLibrary(keys + keys.first() + "missing")
            assertEquals(keys, removed.map { it.identityKey })
            assertTrue(repo.takeFromLibrary(keys).isEmpty())
            val fresh = tracks.first().copy(title = "新录音", uri = "content://replacement/1", lyricsText = "新数据")
            db.upsertTracks(listOf(fresh))
            db.writableDatabase.execSQL(
                "CREATE TRIGGER fail_undo BEFORE INSERT ON tracks WHEN NEW.identity_key='local:ms:2' BEGIN SELECT RAISE(ABORT,'fixture'); END",
            )
            assertTrue(runCatching { repo.restoreToLibrary(removed) }.isFailure)
            assertNull(db.getTrack(keys[1]))
            assertEquals(fresh.uri, db.getTrack(keys.first())?.uri)
            db.writableDatabase.execSQL("DROP TRIGGER fail_undo")
            repo.restoreToLibrary(removed)
            repo.restoreToLibrary(removed)
            assertEquals("新录音", db.getTrack(keys.first())?.title)
            assertEquals(fresh.uri, db.getTrack(keys.first())?.uri)
            assertEquals(fresh.lyricsText, db.getTrack(keys.first())?.lyricsText)
            assertEquals(keys, db.playlistOrder(list.id))
            assertEquals(setOf(keys.last()), db.getFavoriteKeys())
            assertEquals(pending, db.getPendingSyncOps())
            assertEquals(3, db.getTracks(keys).size)
        } finally {
            db.close()
        }
    }
}
