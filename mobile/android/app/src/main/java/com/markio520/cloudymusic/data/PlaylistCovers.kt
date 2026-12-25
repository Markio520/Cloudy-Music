package com.markio520.cloudymusic.data

import android.content.Context
import android.graphics.Bitmap
import android.graphics.BitmapFactory
import android.net.Uri
import android.os.Build
import java.io.File

/** Pictures the user chose for playlists, kept as own files so the originals may move or go. */
internal object PlaylistCovers {
    private const val SIZE = 1024

    private fun files(context: Context, playlistId: String): List<File> =
        folder(context).listFiles { file -> file.name.startsWith(prefix(playlistId)) }.orEmpty().toList()

    private fun folder(context: Context) = File(context.filesDir, "playlist-covers").apply { mkdirs() }

    // Ids come from other devices too, so they never become part of a path as they are.
    private fun prefix(playlistId: String) = com.markio520.cloudymusic.data.local.LocalAudioScanner.safKeyHash(playlistId) + "-"

    /** Address of the copy. Each picture gets a new name: the old one may still be in the image cache. */
    fun save(context: Context, playlistId: String, source: Uri): String {
        val resolver = context.contentResolver
        val bounds = BitmapFactory.Options().apply { inJustDecodeBounds = true }
        resolver.openInputStream(source).use { BitmapFactory.decodeStream(it, null, bounds) }
        val options = BitmapFactory.Options().apply { inSampleSize = sampleSize(bounds.outWidth, bounds.outHeight, SIZE) }
        val read = requireNotNull(resolver.openInputStream(source).use { BitmapFactory.decodeStream(it, null, options) })
        val side = minOf(read.width, read.height)
        val square = Bitmap.createBitmap(read, (read.width - side) / 2, (read.height - side) / 2, side, side)
        val scaled = if (side > SIZE) Bitmap.createScaledBitmap(square, SIZE, SIZE, true) else square
        val old = files(context, playlistId)
        val target = File(folder(context), prefix(playlistId) + System.currentTimeMillis() + ".webp")
        try {
            target.outputStream().use {
                @Suppress("DEPRECATION")
                val format = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.R) Bitmap.CompressFormat.WEBP_LOSSY else Bitmap.CompressFormat.WEBP
                check(scaled.compress(format, 88, it))
            }
        } catch (e: Exception) {
            target.delete()
            throw e
        }
        old.forEach { it.delete() }
        return Uri.fromFile(target).toString()
    }

    fun delete(context: Context, playlistId: String) = files(context, playlistId).forEach { it.delete() }
}

/** Largest power of two that still leaves both sides at [target] or more. */
internal fun sampleSize(width: Int, height: Int, target: Int): Int {
    var size = 1
    while (minOf(width, height) / (size * 2) >= target) size *= 2
    return size
}
