package com.markio520.cloudymusic.data.download

import android.app.Application
import android.graphics.Bitmap
import android.graphics.BitmapFactory
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.rules.TemporaryFolder
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config

@RunWith(RobolectricTestRunner::class)
@Config(sdk = [35], application = Application::class)
class DownloadCoverTest {
    @get:Rule val folder = TemporaryFolder()

    @Test fun webpWithMisleadingNameBecomesAnEmbeddableJpeg() {
        val source = folder.newFile("art.jpg.tmp")
        val target = folder.root.resolve("art.jpg")
        val bitmap = Bitmap.createBitmap(20, 20, Bitmap.Config.ARGB_8888)
        bitmap.eraseColor(android.graphics.Color.RED)
        assertTrue(source.outputStream().use { bitmap.compress(Bitmap.CompressFormat.WEBP_LOSSLESS, 100, it) })
        assertTrue(convertWebpForTags(source, target))
        val bounds = BitmapFactory.Options().apply { inJustDecodeBounds = true }
        BitmapFactory.decodeFile(target.path, bounds)
        assertEquals("image/jpeg", bounds.outMimeType)
        assertEquals(20, bounds.outWidth)
        assertFalse(convertWebpForTags(target, source))
    }
}
