package com.markio520.cloudymusic

import android.content.Context
import android.content.ContextWrapper
import com.markio520.cloudymusic.core.ResolvedStream
import com.markio520.cloudymusic.data.CloudyRepository
import com.markio520.cloudymusic.data.download.CoverCache
import com.markio520.cloudymusic.data.download.DownloadManager
import com.markio520.cloudymusic.data.download.DownloadStatus
import com.markio520.cloudymusic.model.TrackItem
import java.io.File
import java.net.InetAddress
import java.net.ServerSocket
import java.net.Socket
import java.util.concurrent.CopyOnWriteArrayList
import kotlin.concurrent.thread
import kotlinx.coroutines.runBlocking
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.rules.TemporaryFolder

/** × on the downloads page can be taken back, partial data included. */
@OptIn(coil.annotation.ExperimentalCoilApi::class)
class DownloadUndoTest {
    @get:Rule val temp = TemporaryFolder()

    private val context by lazy {
        object : ContextWrapper(null) {
            override fun getDatabasePath(name: String): File = File(temp.root, name)
            override fun getFilesDir(): File = File(temp.root, "files").apply { mkdirs() }
            override fun getCacheDir(): File = File(temp.root, "cache").apply { mkdirs() }
            override fun getApplicationContext(): Context = this
        }
    }

    /** Sends 100 000 of 300 000 bytes and then stalls. A Range request gets the next 100 000. */
    private class Server : AutoCloseable {
        private val socket = ServerSocket(0, 10, InetAddress.getLoopbackAddress())
        private val open = CopyOnWriteArrayList<Socket>()
        val ranges = CopyOnWriteArrayList<String>()
        val url = "http://127.0.0.1:${socket.localPort}/song"

        init {
            thread(isDaemon = true) {
                while (true) {
                    val client = runCatching { socket.accept() }.getOrNull() ?: break
                    open += client
                    thread(isDaemon = true) { runCatching { answer(client) } }
                }
            }
        }

        private fun answer(client: Socket) {
            val input = client.getInputStream().bufferedReader()
            val headers = generateSequence { input.readLine()?.takeIf { it.isNotEmpty() } }.toList()
            val range = headers.firstOrNull { it.startsWith("Range:", true) }?.substringAfter("bytes=")?.substringBefore('-')?.toInt()
            ranges += range?.toString().orEmpty()
            val head = if (range == null) "HTTP/1.1 200 OK\r\nContent-Length: 300000\r\nAccept-Ranges: bytes\r\n"
                else "HTTP/1.1 206 Partial Content\r\nContent-Length: ${300000 - range}\r\nContent-Range: bytes $range-299999/300000\r\n"
            client.getOutputStream().run {
                write("${head}ETag: \"v1\"\r\n\r\n".toByteArray())
                write(ByteArray(100_000))
                flush()
            }
        }

        /** Ends the stalled answers; the JVM's disconnect() waits for a blocked read, the phone's does not. */
        fun drop() = open.forEach { it.close() }

        override fun close() {
            socket.close()
            drop()
        }
    }

    private fun waitUntil(what: String, done: () -> Boolean) {
        val end = System.nanoTime() + 10_000_000_000
        while (!done()) {
            assertTrue(what, System.nanoTime() < end)
            Thread.sleep(5)
        }
    }

    private fun manager(server: Server, undoWindowMs: Long = 30_000L): DownloadManager {
        val repository = CloudyRepository(context)
        repository.db.putState("downloads_wifi_only", "false")
        return DownloadManager(
            context, repository, CoverCache(File(context.cacheDir, "image_cache"), { 128 }, {}),
            resolver = { _, _ -> ResolvedStream(server.url, "flac", 0, 0, "", true) },
            online = { true }, undoWindowMs = undoWindowMs,
        )
    }

    private fun song(key: String) = TrackItem("src:one:$key", "歌$key", "歌手", sourceId = "one", sourceKey = key, rawSourceJson = "{}")
    private fun part(id: String) = File(temp.root, "cache/download_tmp/$id.part")

    private fun DownloadManager.startOne(key: String = "1"): String {
        runBlocking { enqueueTracks(listOf(song(key))) }
        val id = tasks.value.first { it.sourceKey == key }.id
        waitUntil("part data has to arrive") { part(id).length() == 100_000L }
        return id
    }

    @Test
    fun undoResumesARunningDownloadFromTheKeptPart() {
        Server().use { server ->
            val downloads = manager(server)
            val id = downloads.startOne()
            val undo = downloads.removeUndoable(id)
            waitUntil("removed") { downloads.tasks.value.isEmpty() }
            server.drop()
            Thread.sleep(300) // the stopped job has finished its own cleanup
            assertEquals(100_000L, part(id).length())

            undo()
            waitUntil("resumed") { part(id).length() == 200_000L }
            assertEquals(listOf("", "100000"), server.ranges.toList())
            assertEquals(id, downloads.tasks.value.single().id)
            downloads.close()
        }
    }

    @Test
    fun undoPutsAPausedTaskBackInItsPlace() {
        Server().use { server ->
            val downloads = manager(server)
            runBlocking { downloads.enqueueTracks(listOf(song("1"), song("2"), song("3"))) }
            downloads.pauseAllActive()
            waitUntil("paused") { downloads.tasks.value.all { it.status == DownloadStatus.PAUSED } }
            val before = downloads.tasks.value.map { it.id }
            val undo = downloads.removeUndoable(before[1])
            undo() // straight away, before the removal has run
            downloads.pauseTask(before[0]) // controls keep their order; wait for a later one
            waitUntil("restored") { downloads.tasks.value.map { it.id } == before }
            assertEquals(DownloadStatus.PAUSED, downloads.tasks.value[1].status)
            downloads.close()
        }
    }

    @Test
    fun afterTheUndoWindowThePartIsGoneAndUndoDoesNothing() {
        Server().use { server ->
            val downloads = manager(server, undoWindowMs = 200)
            val id = downloads.startOne()
            val undo = downloads.removeUndoable(id)
            waitUntil("part removed when the time is over") { downloads.tasks.value.isEmpty() && !part(id).exists() }
            undo()
            Thread.sleep(300)
            assertTrue(downloads.tasks.value.isEmpty())
            downloads.close()
        }
    }

    @Test
    fun theSameSongAskedForAgainIsNotDoubled() {
        Server().use { server ->
            val downloads = manager(server)
            val id = downloads.startOne()
            val undo = downloads.removeUndoable(id)
            waitUntil("removed") { downloads.tasks.value.isEmpty() }
            runBlocking { downloads.enqueueTracks(listOf(song("1"))) }
            val newId = downloads.tasks.value.single().id
            undo()
            waitUntil("old part dropped") { !part(id).exists() }
            assertEquals(listOf(newId), downloads.tasks.value.map { it.id })
            downloads.close()
        }
    }

    @Test
    fun aPartHeldWhenTheAppEndedIsRemovedAtTheNextStart() {
        Server().use { server ->
            val first = manager(server)
            val id = first.startOne()
            first.removeUndoable(id)
            waitUntil("removed") { first.tasks.value.isEmpty() }
            first.close()
            assertTrue(part(id).exists())

            val second = manager(server)
            waitUntil("swept") { !part(id).exists() }
            second.close()
        }
    }
}
