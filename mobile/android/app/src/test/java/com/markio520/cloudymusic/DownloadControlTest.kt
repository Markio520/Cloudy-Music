package com.markio520.cloudymusic

import android.content.Context
import android.content.ContextWrapper
import com.markio520.cloudymusic.core.ResolvedStream
import com.markio520.cloudymusic.data.CloudyRepository
import com.markio520.cloudymusic.data.download.BackgroundMode
import com.markio520.cloudymusic.data.download.CoverCache
import com.markio520.cloudymusic.data.download.DownloadFileNameHelper
import com.markio520.cloudymusic.data.download.DownloadManager
import com.markio520.cloudymusic.data.download.DownloadStatus
import com.markio520.cloudymusic.data.download.DownloadTask
import com.markio520.cloudymusic.data.download.DownloadWork
import com.markio520.cloudymusic.data.download.backgroundMode
import com.markio520.cloudymusic.data.download.downloadWork
import com.markio520.cloudymusic.model.TrackItem
import java.io.File
import java.net.InetAddress
import java.net.ServerSocket
import java.net.Socket
import java.util.concurrent.CountDownLatch
import java.util.concurrent.TimeUnit
import kotlin.concurrent.thread
import kotlinx.coroutines.runBlocking
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.rules.TemporaryFolder

@OptIn(coil.annotation.ExperimentalCoilApi::class)
class DownloadControlTest {
    @get:Rule
    val temp = TemporaryFolder()

    private val context by lazy {
        object : ContextWrapper(null) {
            override fun getDatabasePath(name: String): File = File(temp.root, name)
            override fun getFilesDir(): File = File(temp.root, "files").apply { mkdirs() }
            override fun getCacheDir(): File = File(temp.root, "cache").apply { mkdirs() }
            override fun getApplicationContext(): Context = this
        }
    }

    /** Sends a complete song; a request for `/cover` is accepted and never answered. */
    private class Server : AutoCloseable {
        private val socket = ServerSocket(0, 10, InetAddress.getLoopbackAddress())
        private val open = mutableListOf<Socket>()
        val coverRequested = CountDownLatch(1)
        val url = "http://127.0.0.1:${socket.localPort}"

        init {
            thread(isDaemon = true) {
                while (true) {
                    val client = runCatching { socket.accept() }.getOrNull() ?: break
                    synchronized(open) { open += client }
                    thread(isDaemon = true) { runCatching { answer(client) } }
                }
            }
        }

        private fun answer(client: Socket) {
            val path = client.getInputStream().bufferedReader().readLine().split(' ')[1]
            if (path == "/cover") {
                coverRequested.countDown()
                return
            }
            val body = "fLaC".toByteArray() + ByteArray(300_000)
            client.getOutputStream().run {
                write("HTTP/1.1 200 OK\r\nContent-Length: ${body.size}\r\nConnection: close\r\n\r\n".toByteArray())
                write(body)
                flush()
            }
            client.close()
        }

        override fun close() {
            socket.close()
            synchronized(open) { open.forEach { it.close() } }
        }
    }

    private fun waitUntil(ms: Long, what: String, done: () -> Boolean) {
        val end = System.nanoTime() + ms * 1_000_000
        while (!done()) {
            assertTrue(what, System.nanoTime() < end)
            Thread.sleep(5)
        }
    }

    private fun leftovers(): List<String> = listOf("cache/download_tmp", "files/downloaded_covers", "files/downloaded_lyrics")
        .flatMap { File(temp.root, it).list().orEmpty().toList() }

    @Test
    fun cancellingDuringAHangingCoverRequestIsImmediateAndLeavesNothing() = runBlocking {
        Server().use { server ->
            val repository = CloudyRepository(context)
            repository.db.putState("downloads_wifi_only", "false")
            val covers = CoverCache(File(context.cacheDir, "image_cache"), { 128 }, {})
            val downloads = DownloadManager(
                context, repository, covers,
                resolver = { _, _ -> ResolvedStream("${server.url}/song", "flac", 0, 0, "", true) },
                online = { true },
            )
            fun song(key: String) = TrackItem(
                "src:one:$key", "歌$key", "歌手", sourceId = "one", sourceKey = key,
                coverUri = "${server.url}/cover", rawSourceJson = "{}",
            )
            downloads.enqueueTracks(listOf(song("1")))
            assertTrue(server.coverRequested.await(20, TimeUnit.SECONDS))

            val started = System.nanoTime()
            downloads.cancelTask(downloads.tasks.value.single().id)
            waitUntil(200, "cancel has to take effect at once") { downloads.tasks.value.isEmpty() }
            // Other controls are not held up either.
            downloads.enqueueTracks(listOf(song("2")))
            downloads.pauseAllActive()
            waitUntil(500, "pause has to take effect at once") {
                downloads.tasks.value.single().status == DownloadStatus.PAUSED
            }
            assertTrue((System.nanoTime() - started) / 1_000_000 < 1_000)
            downloads.cancelTask(downloads.tasks.value.single().id)
            waitUntil(5_000, "everything of a cancelled download is removed, left: ${leftovers()}") { leftovers().isEmpty() }
            assertTrue(repository.db.getAllTracks().isEmpty())
            downloads.close()
        }
    }

    private fun task(id: String, status: DownloadStatus, done: Long = 0, total: Long = 0) =
        DownloadTask(id = id, trackIdentityKey = id, title = "歌$id", artist = "", status = status, downloadedBytes = done, totalBytes = total)

    @Test
    fun backgroundWorkStartsWithATaskAndEndsWithTheLast() {
        val queued = listOf(task("1", DownloadStatus.QUEUED), task("2", DownloadStatus.QUEUED))
        assertEquals(DownloadWork(2, "", -1), downloadWork(queued))
        val running = listOf(task("1", DownloadStatus.DOWNLOADING, 30, 100), queued[1])
        assertEquals(DownloadWork(2, "歌1", 30), downloadWork(running))
        assertNull(downloadWork(listOf(task("1", DownloadStatus.COMPLETED), task("2", DownloadStatus.PAUSED), task("3", DownloadStatus.FAILED))))

        assertEquals(BackgroundMode.NONE, backgroundMode(35, null, true))
        assertEquals(BackgroundMode.NONE, backgroundMode(30, null, true))
        assertEquals(BackgroundMode.SERVICE, backgroundMode(33, downloadWork(running), true))
        assertEquals(BackgroundMode.JOB, backgroundMode(34, downloadWork(running), true))
        // Waiting for Wi-Fi: the system job waits by itself, the service must not run for hours.
        assertEquals(BackgroundMode.JOB, backgroundMode(34, downloadWork(queued), false))
        assertEquals(BackgroundMode.NONE, backgroundMode(33, downloadWork(queued), false))
    }

    @Test
    fun longNamesFitTheFileSystemAndKeepWholeCharacters() {
        val family = "👨‍👩‍👧‍👦"
        val samples = listOf(
            "汉".repeat(200) to "歌手",
            family.repeat(40) to "",
            "短歌名" to "很多位歌手、".repeat(60),
            "汉".repeat(90) + family.repeat(20) to family.repeat(30),
        )
        for ((title, artist) in samples) {
            val name = DownloadFileNameHelper.sanitizeFileName(title, artist, "flac")
            var taken = setOf(name)
            repeat(3) {
                val next = DownloadFileNameHelper.resolveConflictName(name, taken)
                assertFalse(next in taken)
                taken = taken + next
            }
            for (file in taken) {
                val lyrics = file.removeSuffix(".flac") + ".lrc"
                assertTrue(file, file.endsWith(".flac") && file.toByteArray().size <= 255)
                assertEquals("no half characters", file, file.toByteArray().toString(Charsets.UTF_8))
                assertEquals("no half families", 0, file.replace(family, "").count { it.isSurrogate() || it == '\u200D' })
                assertTrue(File(temp.root, file).createNewFile() && File(temp.root, lyrics).createNewFile())
            }
        }
        assertTrue(DownloadFileNameHelper.sanitizeFileName("短歌名", "很多位歌手、".repeat(60), "mp3").endsWith(" - 短歌名.mp3"))
        // The name made by the shared core gets its number checked too.
        val full = "汉".repeat(83) + ".flac"
        assertTrue(DownloadFileNameHelper.resolveConflictName(full, setOf(full)).toByteArray().size <= 255)
    }

    @Test
    fun aLyricsFileThatGotAnotherExtensionIsNoticed() {
        assertTrue(DownloadFileNameHelper.keepsExtension("歌.lrc", "歌.lrc"))
        assertTrue(DownloadFileNameHelper.keepsExtension("歌.lrc", "歌 (1).LRC"))
        assertTrue(DownloadFileNameHelper.keepsExtension("歌.lrc", null))
        assertFalse(DownloadFileNameHelper.keepsExtension("歌.lrc", "歌.lrc.txt"))
    }

    @Test
    fun coversStayReadableAfterClearingAndANewLimitCountsFromTheNextStart() {
        val dir = File(temp.root, "covers")
        File(dir, "stray.0").apply { parentFile!!.mkdirs(); writeText("left over") }
        var limit = 256
        fun open() = CoverCache(dir, { limit }, { limit = it })
        val cache = open()
        val disk = cache.disk
        assertFalse(File(dir, "stray.0").exists())
        put(cache, "before")
        cache.clear()
        put(cache, "after")
        repeat(5) { cache.setLimitMb(200 + it) }
        assertTrue(disk === cache.disk)
        assertEquals("after", read(cache, "after"))
        disk.shutdown()

        val reopened = open()
        assertEquals("after", read(reopened, "after"))
        assertNull(read(reopened, "before"))
        assertEquals(204L * 1024 * 1024, reopened.disk.maxSize)
        reopened.disk.shutdown()
    }

    private fun put(cache: CoverCache, key: String) {
        val editor = checkNotNull(cache.disk.openEditor(key))
        editor.metadata.toFile().writeText("")
        editor.data.toFile().writeText(key)
        editor.commit()
    }

    private fun read(cache: CoverCache, key: String): String? =
        cache.disk.openSnapshot(key)?.use { it.data.toFile().readText() }
}
