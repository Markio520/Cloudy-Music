package com.markio520.cloudymusic.data

import android.content.ContextWrapper
import com.markio520.cloudymusic.data.local.CloudyDatabase
import com.markio520.cloudymusic.model.TrackItem
import java.io.File
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.rules.TemporaryFolder

class MovedLibraryTest {
    @get:Rule
    val temp = TemporaryFolder()

    private val cleared = mutableListOf<String>()
    private val context by lazy {
        object : ContextWrapper(null) {
            override fun getDatabasePath(name: String) = File(temp.root, name)
            override fun getFilesDir(): File = temp.root
            override fun getNoBackupFilesDir() = File(temp.root, "no_backup").apply { mkdirs() }
            override fun getApplicationContext() = this
            override fun deleteSharedPreferences(name: String) = cleared.add(name)
        }
    }

    private fun <T> library(use: (CloudyDatabase) -> T): T = CloudyDatabase(context).let { db -> use(db).also { db.close() } }
    private val song = TrackItem(identityKey = "local:ms:1", title = "歌", artist = "歌手", uri = "content://media/1", sourceKey = "ms:1")

    @Test
    fun aCopiedLibraryForgetsWhatBelongsToTheOldPhone() {
        MovedLibrary.check(context)
        library { db ->
            db.upsertTracks(listOf(song))
            db.setFavorite(song.identityKey, true)
        }
        MovedLibrary.check(context)
        assertTrue("同一台手机不清", cleared.isEmpty())
        assertEquals("content://media/1", library { it.getAllTracks().single().uri })

        File(context.noBackupFilesDir, "installed").delete()
        MovedLibrary.check(context)
        assertEquals(listOf("cloudy_secure_cloud_creds", "consent", "hints"), cleared)
        library { db ->
            assertEquals("", db.getAllTracks().single().uri)
            assertEquals("收藏还在", setOf(song.identityKey), db.getFavoriteKeys())
            db.upsertTracks(listOf(song))
        }
        MovedLibrary.check(context)
        assertEquals("只清一次", "content://media/1", library { it.getAllTracks().single().uri })
        assertEquals(3, cleared.size)
    }

    @Test
    fun aFirstStartAndAnUpdateClearNothing() {
        MovedLibrary.check(context)
        assertTrue(cleared.isEmpty())
        File(context.noBackupFilesDir, "installed").delete()
        temp.newFile("cloudy_music_library.db").writeBytes(ByteArray(100).also { it[63] = 2 })
        MovedLibrary.check(context)
        assertTrue(cleared.isEmpty())
    }
}
