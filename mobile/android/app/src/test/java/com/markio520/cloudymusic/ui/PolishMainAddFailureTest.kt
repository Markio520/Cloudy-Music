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
class PolishMainAddFailureTest {
    private val songs = List(3) { TrackItem("local:$it", "合成 $it", "样本", uri = "content://test/$it", sourceKey = "id$it") }

    @Test fun savingAQueueCannotLeaveAnEmptyHeaderOrPendingCloudCreate() = runBlocking {
        val repo = CloudyRepository(RuntimeEnvironment.getApplication())
        val db = repo.db
        try {
            val before = repo.getPlaylists()
            val pending = db.getPendingSyncOps()
            db.writableDatabase.execSQL(
                "CREATE TRIGGER block_save BEFORE INSERT ON playlist_tracks WHEN NEW.identity_key='local:1' BEGIN SELECT RAISE(ABORT,'fixture'); END",
            )
            assertTrue(runCatching { repo.createPopulatedPlaylist("队列", songs) }.isFailure)
            assertEquals(before, repo.getPlaylists())
            assertEquals(pending, db.getPendingSyncOps())
            assertTrue(songs.all { db.getTrack(it.identityKey) == null })
            db.writableDatabase.execSQL("DROP TRIGGER block_save")
            val playlist = repo.createPopulatedPlaylist("队列", songs + songs.first())
            assertEquals(3, playlist.trackCount)
            assertEquals(songs.map { it.identityKey }, db.playlistOrder(playlist.id))
        } finally {
            db.close()
        }
    }

    @Test fun removedDestinationIsNotReportedAsAnAlreadyAddedSong() = runBlocking {
        val repo = CloudyRepository(RuntimeEnvironment.getApplication())
        val db = repo.db
        try {
            val id = repo.createPlaylist("目标").id
            repo.deletePlaylist(id)
            val pending = db.getPendingSyncOps()
            val single = runCatching { repo.addTrackToPlaylist(id, songs.first()) }
            val batch = runCatching { repo.addTracksToPlaylist(id, songs) }
            assertEquals(pending, db.getPendingSyncOps())
            assertFalse(db.playlistExists(id))
            assertTrue("single=$single batch=$batch", single.isFailure && batch.isFailure)
        } finally {
            db.close()
        }
    }

    @Test fun silentlySkippedInsertRollsBackTheWholeBatchAndCanBeRetried() = runBlocking {
        val repo = CloudyRepository(RuntimeEnvironment.getApplication())
        val db = repo.db
        try {
            val id = repo.createPlaylist("目标").id
            val pending = db.getPendingSyncOps()
            db.writableDatabase.execSQL(
                "CREATE TRIGGER skip_one BEFORE INSERT ON playlist_tracks WHEN NEW.identity_key='local:1' BEGIN SELECT RAISE(IGNORE); END",
            )
            val result = runCatching { repo.addTracksToPlaylist(id, songs) }
            assertTrue("result=$result order=${db.playlistOrder(id)}", result.isFailure)
            assertEquals(emptyList<String>(), db.playlistOrder(id))
            assertEquals(pending, db.getPendingSyncOps())
            assertTrue(songs.all { db.getTrack(it.identityKey) == null })
            db.writableDatabase.execSQL("DROP TRIGGER skip_one")
            assertEquals(3 to 0, repo.addTracksToPlaylist(id, songs))
            assertEquals(0 to 3, repo.addTracksToPlaylist(id, songs))
            assertEquals(songs.map { it.identityKey }, db.playlistOrder(id))
        } finally {
            db.close()
        }
    }
}
