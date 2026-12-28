package com.markio520.cloudymusic

import android.app.Application
import android.graphics.Bitmap
import coil.memory.MemoryCache
import com.markio520.cloudymusic.data.local.ArtworkRequests
import com.markio520.cloudymusic.data.local.MissingArtwork
import com.markio520.cloudymusic.data.local.resolveArtwork
import java.io.ByteArrayOutputStream
import java.io.IOException
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.CoroutineStart
import kotlinx.coroutines.async
import kotlinx.coroutines.awaitAll
import kotlinx.coroutines.cancelAndJoin
import kotlinx.coroutines.runBlocking
import org.junit.Assert.assertEquals
import org.junit.Assert.assertSame
import org.junit.Assert.assertTrue
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.RuntimeEnvironment
import org.robolectric.annotation.Config

@RunWith(RobolectricTestRunner::class)
@Config(sdk = [35], application = Application::class)
class PolishPerfArtworkTest {
    @Test
    fun coldWarmPermissionsAndViewportChurn() = runBlocking {
        val png = ByteArrayOutputStream().use {
            val image = Bitmap.createBitmap(512, 384, Bitmap.Config.ARGB_8888)
            check(image.compress(Bitmap.CompressFormat.PNG, 100, it))
            image.recycle()
            it.toByteArray()
        }
        repeat(10) { round ->
            val requests = ArtworkRequests<Bitmap>()
            val cache = MemoryCache.Builder(RuntimeEnvironment.getApplication()).maxSizeBytes(2 * 1024 * 1024).build()
            val misses = MissingArtwork { 1L }
            val model = "content://synthetic/1;v=2"
            val key = MemoryCache.Key("$model@128")
            var reads = 0
            var denied = true
            suspend fun resolve(): Bitmap = resolveArtwork(
                model, misses, { null }, { if (denied) throw SecurityException() else { reads++; png } }, null, 128,
            )
            assertTrue(runCatching { resolve() }.exceptionOrNull() is SecurityException)
            denied = false
            val gate = CompletableDeferred<Unit>()
            val shared = List(32) {
                async(start = CoroutineStart.UNDISPATCHED) {
                    requests.load(model, 128) { gate.await(); resolve() }
                }
            }
            val cold = System.nanoTime()
            gate.complete(Unit)
            val pixels = shared.awaitAll()
            val coldNs = System.nanoTime() - cold
            assertEquals(1, reads)
            pixels.forEach { assertSame(pixels.first(), it) }
            cache[key] = MemoryCache.Value(pixels.first())
            val warm = System.nanoTime()
            repeat(32) { assertSame(pixels.first(), cache[key]?.bitmap) }
            val warmNs = System.nanoTime() - warm
            var emptyReads = 0
            repeat(32) {
                val failure = runCatching {
                    resolveArtwork("absent", misses, { null }, { emptyReads++; null }, null, 128)
                }
                assertTrue(failure.exceptionOrNull() is IOException)
            }
            assertEquals(1, emptyReads)
            val ready = CompletableDeferred<Unit>()
            var active = 0
            var peak = 0
            var starts = 0
            val distinct = List(32) { id ->
                async(start = CoroutineStart.UNDISPATCHED) {
                    requests.load("song$id", 128) {
                        starts++
                        peak = maxOf(peak, ++active)
                        ready.await()
                        active--
                        pixels.first()
                    }
                }
            }
            distinct.drop(2).forEach { it.cancelAndJoin() }
            ready.complete(Unit)
            distinct.take(2).awaitAll()
            assertEquals(2, peak)
            assertEquals(2, starts)
            if (round >= 3) println(
                "ART round=${round - 2} cold32ns=$coldNs coil32ns=$warmNs decodes=$reads " +
                    "pixelBytes=${pixels.first().byteCount} absentReads=$emptyReads peak=$peak cancelled=${distinct.count { it.isCancelled }}",
            )
            cache.clear()
        }
    }
}
