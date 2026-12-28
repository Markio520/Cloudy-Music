package com.markio520.cloudymusic

import android.app.Application
import com.markio520.cloudymusic.data.CloudyRepository
import com.markio520.cloudymusic.data.download.CoverCache
import com.markio520.cloudymusic.data.download.DownloadManager
import com.markio520.cloudymusic.data.download.DownloadStateCodec
import com.markio520.cloudymusic.data.download.DownloadStatus
import com.markio520.cloudymusic.data.download.DownloadTask
import java.io.File
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.runBlocking
import kotlinx.coroutines.withTimeout
import org.junit.Assert.assertArrayEquals
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.RuntimeEnvironment
import org.robolectric.annotation.Config

@RunWith(RobolectricTestRunner::class)
@Config(sdk = [35], application = Application::class)
class PolishReviewRestoreTest {
    private val paused = DownloadTask("paused", "demo", "合成", "歌手", status = DownloadStatus.PAUSED, downloadedBytes = 37)
    private val backup = DownloadStateCodec.encodeTasks(listOf(paused))

    private fun restore(primary: String, secondary: String, checkResult: (List<DownloadTask>, File) -> Unit) = runBlocking {
        val app = RuntimeEnvironment.getApplication()
        val repo = CloudyRepository(app)
        File(app.filesDir, "cloudy_downloads.json").writeText(primary)
        repo.db.putState("downloads_tasks_json", secondary)
        val cover = File(app.filesDir, "downloaded_covers/paused.jpg")
        cover.parentFile!!.mkdirs()
        cover.writeBytes(byteArrayOf(1, 2, 3))
        // Cache statistics are published after orphan cleanup. Wait for this marker rather than sleeping.
        val marker = File(app.filesDir, "scenes/user/fixture")
        marker.parentFile!!.mkdirs()
        marker.writeBytes(byteArrayOf(4))
        val manager = DownloadManager(
            app, repo, CoverCache(File(app.cacheDir, "restore-test"), { 128 }, {}), online = { false },
        )
        try {
            withTimeout(10000) {
                manager.awaitRestored()
                manager.cacheStats.first { it.backgroundBytes > 0 }
            }
            checkResult(manager.tasks.value, cover)
        } finally {
            manager.close()
            repo.db.close()
        }
    }

    @Test
    fun truncatedFileFallsBackToPausedDatabaseCopy() = restore("[", backup) { tasks, cover ->
        assertEquals("paused", tasks.single().id)
        assertEquals(DownloadStatus.PAUSED, tasks.single().status)
        assertEquals(37L, tasks.single().downloadedBytes)
        assertTrue(cover.exists())
    }

    @Test
    fun explicitEmptyQueueDoesNotReviveOldBackup() = restore("[]", backup) { tasks, _ ->
        assertTrue(tasks.isEmpty())
    }

    @Test
    fun damagedCopiesCannotProveThatAnOfflineCoverIsOrphaned() = restore("[", "{") { tasks, cover ->
        assertTrue(tasks.isEmpty())
        assertArrayEquals(byteArrayOf(1, 2, 3), cover.readBytes())
    }
}
