package com.markio520.cloudymusic.data.local

import android.content.Context
import android.graphics.Bitmap
import android.graphics.ImageDecoder
import android.media.MediaMetadataRetriever
import android.net.Uri
import android.os.Build
import android.os.CancellationSignal
import android.util.Size
import java.io.FileNotFoundException
import java.io.IOException
import java.nio.ByteBuffer
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.currentCoroutineContext
import kotlinx.coroutines.ensureActive
import kotlinx.coroutines.suspendCancellableCoroutine
import kotlinx.coroutines.sync.Semaphore
import kotlinx.coroutines.sync.withPermit
import kotlin.math.roundToInt

/** Share pixels only while loading. Coil owns the completed bitmap cache and each view gets its own drawable. */
internal class ArtworkRequests<T : Any> {
    private val permits = Semaphore(2)
    private val loading = mutableMapOf<Pair<String, Int>, CompletableDeferred<T>>()

    suspend fun load(uri: String, side: Int, read: suspend () -> T): T {
        val key = uri to side
        while (true) {
            currentCoroutineContext().ensureActive()
            var owner = false
            val pending = synchronized(loading) {
                loading.getOrPut(key) {
                    owner = true
                    CompletableDeferred()
                }
            }
            if (!owner) {
                try {
                    return pending.await()
                } catch (_: CancellationException) {
                    // A recycled owner must not cancel a different, still visible row.
                    currentCoroutineContext().ensureActive()
                    continue
                }
            }
            try {
                val result = permits.withPermit {
                    currentCoroutineContext().ensureActive()
                    read().also { currentCoroutineContext().ensureActive() }
                }
                pending.complete(result)
                return result
            } catch (error: Throwable) {
                synchronized(loading) { loading.remove(key, pending) }
                pending.completeExceptionally(error)
                throw error
            } finally {
                synchronized(loading) { loading.remove(key, pending) }
            }
        }
    }
}

/** Preserve aspect ratio for crop, without decoding an entire panorama to fill a small square. */
internal fun artworkDimensions(width: Int, height: Int, side: Int): Pair<Int, Int> {
    require(width > 0 && height > 0 && side > 0)
    val scale = minOf(1.0, side.toDouble() / minOf(width, height), 2.0 * side / maxOf(width, height))
    return (width * scale).roundToInt().coerceAtLeast(1) to (height * scale).roundToInt().coerceAtLeast(1)
}

internal fun decodeArtwork(source: ImageDecoder.Source, side: Int): Bitmap =
    ImageDecoder.decodeBitmap(source) { decoder, info, _ ->
        val (width, height) = artworkDimensions(info.size.width, info.size.height, side)
        decoder.setTargetSize(width, height)
        decoder.allocator = ImageDecoder.ALLOCATOR_SOFTWARE
        decoder.setOnPartialImageListener { false }
    }

/** An unsupported thumbnail is normal. A provider error, corrupt data or lost permission is not a miss. */
internal suspend fun resolveArtwork(
    key: String,
    misses: MissingArtwork,
    thumbnail: suspend () -> Bitmap?,
    embedded: () -> ByteArray?,
    folder: (() -> ImageDecoder.Source)?,
    side: Int,
): Bitmap {
    if (misses.contains(key)) throw IOException("音频没有嵌入封面")
    val generation = misses.generation
    var failure: Exception? = null
    try {
        thumbnail()?.let { image ->
            currentCoroutineContext().ensureActive()
            val (width, height) = artworkDimensions(image.width, image.height, side)
            return if (width == image.width && height == image.height) image
            else Bitmap.createScaledBitmap(image, width, height, true)
        }
    } catch (e: CancellationException) {
        throw e
    } catch (_: FileNotFoundException) {
        // The provider doesn't have a thumbnail. Try the embedded image.
    } catch (e: Exception) {
        failure = e
    }
    currentCoroutineContext().ensureActive()
    try {
        val bytes = embedded()
        currentCoroutineContext().ensureActive()
        if (bytes != null) return decodeArtwork(ImageDecoder.createSource(ByteBuffer.wrap(bytes)), side)
    } catch (e: CancellationException) {
        throw e
    } catch (e: Exception) {
        failure = e
    }
    currentCoroutineContext().ensureActive()
    if (folder != null) return decodeArtwork(folder(), side)
    if (failure != null) throw failure
    misses.record(key, generation)
    throw IOException("音频没有嵌入封面")
}

internal suspend fun readArtwork(context: Context, key: String, uri: Uri, cover: Uri?, side: Int): Bitmap {
    val resolver = context.contentResolver
    return resolveArtwork(
        key, LocalAudioScanner.missingArtwork,
        thumbnail = {
            if (Build.VERSION.SDK_INT < Build.VERSION_CODES.Q) null else suspendCancellableCoroutine { request ->
                val signal = CancellationSignal()
                request.invokeOnCancellation { signal.cancel() }
                request.resumeWith(runCatching { resolver.loadThumbnail(uri, Size(side, side), signal) })
            }
        },
        embedded = {
            val retriever = MediaMetadataRetriever()
            try {
                retriever.setDataSource(context, uri)
                retriever.embeddedPicture
            } finally {
                runCatching { retriever.release() }
            }
        },
        folder = cover?.let { { ImageDecoder.createSource(resolver, it) } },
        side = side,
    )
}
