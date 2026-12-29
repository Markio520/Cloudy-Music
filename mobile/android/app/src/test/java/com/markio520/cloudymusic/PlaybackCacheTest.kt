package com.markio520.cloudymusic.data.download

import android.app.Application
import android.content.Context
import android.net.Uri
import androidx.media3.common.util.UnstableApi
import androidx.media3.datasource.DataSource
import androidx.media3.datasource.DataSourceInputStream
import androidx.media3.datasource.DataSpec
import androidx.media3.datasource.cache.SimpleCache
import androidx.test.core.app.ApplicationProvider
import java.io.File
import java.net.InetAddress
import java.net.ServerSocket
import java.util.concurrent.atomic.AtomicInteger
import kotlin.concurrent.thread
import org.junit.Assert.assertArrayEquals
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config

@RunWith(RobolectricTestRunner::class)
@Config(sdk = [35], application = Application::class)
@androidx.annotation.OptIn(UnstableApi::class)
class PlaybackCacheTest {
    private val context: Context get() = ApplicationProvider.getApplicationContext()
    private val directory get() = File(context.cacheDir, "stream_audio")

    private fun DataSource.Factory.bytes(spec: DataSpec): ByteArray =
        DataSourceInputStream(createDataSource(), spec).use { it.readBytes() }

    @Test
    fun cachedRangesAreReusedAcrossPlayersAndLimitsWithoutMixingQualities() {
        val requests = AtomicInteger()
        val low = ByteArray(8192) { it.toByte() }
        val high = ByteArray(16384) { (it + 1).toByte() }
        var limit = 512
        val cache = PlaybackCache(context, { limit }, { limit = it })
        ServerSocket(0, 10, InetAddress.getByName("127.0.0.1")).use { server ->
            thread(isDaemon = true) {
                while (!server.isClosed) {
                    val client = runCatching { server.accept() }.getOrNull() ?: break
                    client.use {
                        val input = it.getInputStream().bufferedReader()
                        val request = input.readLine().orEmpty()
                        while (!input.readLine().isNullOrEmpty()) Unit
                        requests.incrementAndGet()
                        val body = if ("quality=high" in request) high else low
                        val header = "HTTP/1.1 200 OK\r\nContent-Length: ${body.size}\r\nConnection: close\r\n\r\n"
                        it.getOutputStream().apply { write(header.toByteArray()); write(body); flush() }
                    }
                }
            }
            fun spec(quality: String) = DataSpec.Builder()
                .setUri("http://127.0.0.1:${server.localPort}/audio?quality=$quality")
                .setKey("same-song")
                .build()
            val player = cache.dataSourceFactory()
            val other = cache.dataSourceFactory()
            try {
                assertArrayEquals(low, player.bytes(spec("low")))
                assertArrayEquals(low, other.bytes(spec("low")))
                assertArrayEquals(low.copyOfRange(100, 200), other.bytes(spec("low").subrange(100, 100)))
                assertEquals(1, requests.get())
                val active = DataSourceInputStream(player.createDataSource(), spec("low"))
                active.use {
                    assertEquals(0, it.read())
                    cache.setLimitMb(1024)
                    assertEquals(1024, limit)
                    assertArrayEquals(high, other.bytes(spec("high")))
                    assertEquals(1, it.read())
                }
                assertEquals(2, requests.get())
                assertEquals((low.size + high.size).toLong(), cache.size)
                assertTrue(SimpleCache.isCacheFolderLocked(directory))
                cache.clear()
                assertEquals(0L, cache.size)
                assertArrayEquals(high, player.bytes(spec("high")))
                assertEquals(3, requests.get())
            } finally {
                cache.close()
            }
            assertFalse(SimpleCache.isCacheFolderLocked(directory))
        }
    }

    @Test
    fun localPlaybackDoesNotOpenTheStreamCacheOrDeleteDownloads() {
        val cache = PlaybackCache(context, { 512 }, {})
        val song = File(context.filesDir, "synthetic.flac").apply { writeBytes(ByteArray(4096) { 17 }) }
        try {
            val source = cache.dataSourceFactory()
            assertArrayEquals(song.readBytes(), source.bytes(DataSpec(Uri.fromFile(song))))
            assertFalse(SimpleCache.isCacheFolderLocked(directory))
            cache.clear()
            assertEquals(4096L, song.length())
            assertEquals(0L, cache.size)
        } finally {
            cache.close()
        }
    }
}
