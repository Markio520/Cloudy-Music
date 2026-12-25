package com.markio520.cloudymusic.playback

import android.content.ContentProvider
import android.content.ContentValues
import android.content.Context
import android.content.Intent
import android.database.Cursor
import android.graphics.Bitmap
import android.net.Uri
import android.os.Bundle
import android.os.ParcelFileDescriptor
import androidx.core.graphics.drawable.toBitmap
import coil.imageLoader
import coil.request.ImageRequest
import coil.request.SuccessResult
import com.markio520.cloudymusic.CloudyApp
import java.io.FileNotFoundException
import kotlinx.coroutines.runBlocking

/**
 * Covers of library songs for Android Auto. Local covers are addresses only this app can load. An address here names
 * a song, never a file, and works only for the app it was granted to.
 */
class ArtworkProvider : ContentProvider() {
    override fun onCreate(): Boolean = true

    override fun getType(uri: Uri): String = MIME

    override fun openFile(uri: Uri, mode: String): ParcelFileDescriptor {
        val app = context?.applicationContext as? CloudyApp
        val key = uri.pathSegments.singleOrNull()
        val cover = if (app == null || key == null || mode != "r") "" else app.repository.db.getTrack(key)?.coverUri.orEmpty()
        if (app == null || cover.isBlank()) throw FileNotFoundException()
        return openPipeHelper(uri, MIME, null, cover) { output, _, _, _, data ->
            runCatching {
                val request = ImageRequest.Builder(app).data(data).size(SIZE_PX).allowHardware(false).build()
                val picture = runBlocking { app.imageLoader.execute(request) } as? SuccessResult ?: return@runCatching
                ParcelFileDescriptor.AutoCloseOutputStream(output).use {
                    picture.drawable.toBitmap().compress(Bitmap.CompressFormat.JPEG, 85, it)
                }
            }
        }
    }

    override fun query(uri: Uri, projection: Array<out String>?, selection: String?, args: Array<out String>?, order: String?): Cursor? = null
    override fun query(uri: Uri, projection: Array<out String>?, queryArgs: Bundle?, signal: android.os.CancellationSignal?): Cursor? = null
    override fun insert(uri: Uri, values: ContentValues?): Uri? = null
    override fun delete(uri: Uri, selection: String?, args: Array<out String>?): Int = 0
    override fun update(uri: Uri, values: ContentValues?, selection: String?, args: Array<out String>?): Int = 0

    companion object {
        private const val MIME = "image/jpeg"
        private const val SIZE_PX = 320

        /** The address [browser] can load the cover of a song from. Covers on the web need none. */
        internal fun share(context: Context, browser: String, trackKey: String, cover: Uri): Uri {
            if (cover.scheme != "content" && cover.scheme != "file") return cover
            val uri = Uri.Builder().scheme("content").authority("${context.packageName}.artwork").appendPath(trackKey).build()
            runCatching { context.grantUriPermission(browser, uri, Intent.FLAG_GRANT_READ_URI_PERMISSION) }
            return uri
        }
    }
}
