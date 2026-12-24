package com.markio520.cloudymusic.playback

import android.content.Context
import android.graphics.Bitmap
import android.net.Uri
import androidx.core.graphics.drawable.toBitmap
import androidx.media3.common.util.BitmapLoader
import androidx.media3.common.util.UnstableApi
import androidx.media3.common.util.Util
import coil.imageLoader
import coil.request.ErrorResult
import coil.request.ImageRequest
import coil.request.SuccessResult
import com.google.common.util.concurrent.ListenableFuture
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.guava.future

/**
 * Covers for the notification, the lock screen and other media controllers.
 * Local songs name their audio file as the cover, which only the app's own image loader can read.
 */
@UnstableApi
internal class ArtworkBitmapLoader(private val context: Context, private val scope: CoroutineScope) : BitmapLoader {
    override fun supportsMimeType(mimeType: String): Boolean = Util.isBitmapFactorySupportedMimeType(mimeType)

    override fun decodeBitmap(data: ByteArray): ListenableFuture<Bitmap> = load(data)

    override fun loadBitmap(uri: Uri): ListenableFuture<Bitmap> = load(uri)

    private fun load(data: Any): ListenableFuture<Bitmap> = scope.future(Dispatchers.IO) {
        val request = ImageRequest.Builder(context).data(data).size(MAX_ARTWORK_PX).allowHardware(false).build()
        when (val result = context.imageLoader.execute(request)) {
            is SuccessResult -> result.drawable.toBitmap()
            is ErrorResult -> throw result.throwable
        }
    }
}

private const val MAX_ARTWORK_PX = 512
