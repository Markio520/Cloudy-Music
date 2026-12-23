package com.markio520.cloudymusic.data.scene

import android.content.Context
import android.graphics.Bitmap
import android.graphics.ImageDecoder
import android.net.Uri
import android.os.Build
import java.io.File
import kotlin.math.max
import kotlin.math.roundToInt

/** Target size that keeps the aspect ratio and limits the long edge (never upscales). */
fun scaledToLongEdge(width: Int, height: Int, maxEdge: Int): Pair<Int, Int> {
    require(width > 0 && height > 0 && maxEdge > 0)
    val longEdge = max(width, height)
    if (longEdge <= maxEdge) return width to height
    val scale = maxEdge.toDouble() / longEdge
    return (width * scale).roundToInt().coerceAtLeast(1) to (height * scale).roundToInt().coerceAtLeast(1)
}

/**
 * Decodes a picked image (PhotoPicker / ACTION_OPEN_DOCUMENT uri) and writes it as WebP.
 * Runs on the caller's thread: call from Dispatchers.IO.
 *
 * ImageDecoder (API 28+, our minSdk) applies the EXIF orientation while decoding, so the stored
 * file is already upright; the long edge is limited to [maxEdge] during decode to bound memory.
 */
object SceneImageImport {
    fun writeWebp(context: Context, uri: Uri, dest: File, maxEdge: Int = SceneStore.MAX_IMAGE_EDGE, quality: Int = 86) {
        val source = ImageDecoder.createSource(context.contentResolver, uri)
        val bitmap = ImageDecoder.decodeBitmap(source) { decoder, info, _ ->
            val (w, h) = scaledToLongEdge(info.size.width, info.size.height, maxEdge)
            decoder.setTargetSize(w, h)
            decoder.allocator = ImageDecoder.ALLOCATOR_SOFTWARE
            decoder.isMutableRequired = false
        }
        try {
            dest.outputStream().use { out ->
                val format = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.R) {
                    Bitmap.CompressFormat.WEBP_LOSSY
                } else {
                    @Suppress("DEPRECATION")
                    Bitmap.CompressFormat.WEBP
                }
                check(bitmap.compress(format, quality, out)) { "WebP encoding failed" }
            }
        } finally {
            bitmap.recycle()
        }
    }
}
