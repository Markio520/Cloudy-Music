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
class PolishMainHistoryTest {
    private fun track(i: Int) = TrackItem("local:$i", "曲目 $i", "测试", uri = "content://sample/$i", sourceKey = "track$i")

    @Test fun undoIncludesHiddenAndOffPageHistoryAndPreservesNewPlays() = runBlocking {
        val repo = CloudyRepository(RuntimeEnvironment.getApplication())
        val db = repo.db
        try {
            val items = List(1_000) { track(it) }
            db.upsertTracks(items.dropLast(1))
            val connection = db.writableDatabase
            fun sampleAt(key: String, time: Long) = connection.execSQL(
                "INSERT OR REPLACE INTO recent_plays(identity_key,played_at) VALUES(?,?)", arrayOf(key, time),
            )
            val before = items.mapIndexed { index, item -> item.identityKey to (1000L + index) }.toMap()
            before.forEach { (key, time) -> sampleAt(key, time) }
            fun read() = connection.rawQuery("SELECT identity_key, played_at FROM recent_plays", null).use { cursor ->
                buildMap<String, Long> { while (cursor.moveToNext()) put(cursor.getString(0), cursor.getLong(1)) }
            }
            assertEquals(before, read())
            assertEquals(500, repo.getRecentTracksWithTimestamps().size)
            assertEquals(1_000, db.recentPlayCount())
            val undo = repo.clearRecentPlays()
            assertEquals(before, undo.clearedItems.toMap())
            assertTrue(read().isEmpty())
            sampleAt("local:0", 9900L)
            sampleAt("local:1", 9999L)
            sampleAt("local:new", 9998L)
            connection.execSQL(
                "CREATE TRIGGER no_restore BEFORE INSERT ON recent_plays WHEN NEW.identity_key='local:26' BEGIN SELECT RAISE(ABORT,'fixture'); END",
            )
            val current = read()
            assertTrue(runCatching { repo.restoreRecentPlays(undo) }.isFailure)
            assertEquals(current, read())
            connection.execSQL("DROP TRIGGER no_restore")
            repo.restoreRecentPlays(undo)
            val expected = before + mapOf("local:0" to 9900L, "local:1" to 9999L, "local:new" to 9998L)
            val after = read()
            println("before=${before.size} displayed=500 restored=${after.size} hidden=${after["local:999"]}")
            assertEquals(expected.size, after.size)
            assertEquals(expected, after)
            repo.restoreRecentPlays(undo)
            assertEquals(expected, read())
            connection.execSQL(
                "CREATE TRIGGER no_delete BEFORE DELETE ON recent_plays WHEN OLD.identity_key='local:21' BEGIN SELECT RAISE(ABORT,'fixture'); END",
            )
            assertTrue(runCatching { repo.clearRecentPlays() }.isFailure)
            assertEquals(expected, read())
            assertTrue(runCatching { repo.deleteRecentPlays(listOf("local:1", "local:21")) }.isFailure)
            assertEquals(expected, read())
            connection.execSQL("DROP TRIGGER no_delete")
            assertEquals(2, repo.deleteRecentPlays(listOf("local:1", "local:21", "local:1", "absent")))
            assertEquals(expected - "local:1" - "local:21", read())
        } finally {
            db.close()
        }
    }

    @Test fun repeatedFavoriteChangesAreCountedAndQueuedOnlyOnce() = runBlocking {
        val repo = CloudyRepository(RuntimeEnvironment.getApplication())
        try {
            val song = track(42)
            val repeated = listOf(song, song, song)
            val added = repo.setFavoriteBatch(repeated, true)
            val count = repo.db.getPendingSyncOps().size
            val removed = repo.setFavoriteBatch(repeated, false)
            assertEquals("added, queued, removed", listOf(1, 1, 1), listOf(added, count, removed))
            assertTrue(repo.db.getFavoriteKeys().isEmpty())
        } finally {
            repo.db.close()
        }
    }
}
