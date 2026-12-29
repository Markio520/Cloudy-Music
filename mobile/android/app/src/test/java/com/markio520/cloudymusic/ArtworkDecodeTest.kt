package com.markio520.cloudymusic

import android.Manifest
import android.app.Application
import android.database.Cursor
import android.graphics.Bitmap
import android.graphics.ImageDecoder
import android.graphics.drawable.BitmapDrawable
import android.net.Uri
import android.provider.MediaStore
import androidx.compose.ui.graphics.Color
import com.markio520.cloudymusic.ui.components.averageColor
import com.markio520.cloudymusic.data.local.LocalAudioScanner
import com.markio520.cloudymusic.data.local.MissingArtwork
import com.markio520.cloudymusic.data.local.ScanIndex
import com.markio520.cloudymusic.data.local.resolveArtwork
import java.io.ByteArrayOutputStream
import java.io.FileNotFoundException
import java.io.IOException
import java.nio.ByteBuffer
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.runBlocking
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.Robolectric
import org.robolectric.RobolectricTestRunner
import org.robolectric.RuntimeEnvironment
import org.robolectric.Shadows.shadowOf
import org.robolectric.annotation.Config

@RunWith(RobolectricTestRunner::class)
@Config(sdk = [35], application = Application::class)
class ArtworkDecodeTest {
    private val misses = MissingArtwork()
    private val key = "content://synthetic/1"

    class VersionedAudio : ReadOnlyProvider() {
        var generation = 1L
        var bytes = 1234L

        override fun query(uri: Uri, projection: Array<out String>?, selection: String?, args: Array<out String>?, sort: String?): Cursor =
            cursor(requireNotNull(projection), listOf(mapOf(
                MediaStore.Audio.Media._ID to 64L,
                MediaStore.Audio.Media.ALBUM_ID to 7L,
                MediaStore.Audio.Media.TRACK to 2007,
                MediaStore.MediaColumns.CD_TRACK_NUMBER to "07/14",
                MediaStore.MediaColumns.DISC_NUMBER to "3/4",
                MediaStore.MediaColumns.ALBUM_ARTIST to "合辑乐队",
                MediaStore.Audio.Media.YEAR to 2023,
                MediaStore.Audio.Media.DATE_MODIFIED to 10L,
                MediaStore.MediaColumns.GENERATION_MODIFIED to generation,
                MediaStore.MediaColumns.SIZE to bytes,
                MediaStore.Audio.Media.DISPLAY_NAME to "synthetic.flac",
                MediaStore.Audio.Media.DURATION to 50_000L,
            )))
    }

    @Test
    fun mediaStoreRefreshesTheSameUriEvenWithinOneSecond() = runBlocking {
        val app = RuntimeEnvironment.getApplication()
        val media = Robolectric.buildContentProvider(VersionedAudio::class.java).create("media").get()
        shadowOf(app).grantPermissions(Manifest.permission.READ_MEDIA_AUDIO)
        val original = requireNotNull(LocalAudioScanner.listMediaStore(app).pending.single().known)
        assertEquals(3, original.discNumber)
        assertEquals(7, original.trackNumber)
        assertEquals(14, original.totalTrackCount)
        assertEquals("合辑乐队", original.albumArtist)
        assertEquals(2023, original.year)
        assertEquals("未知歌手", original.artist)
        val index = ScanIndex(mapOf(original.uri to original), 100_000L)
        suspend fun rescan() = LocalAudioScanner.listMediaStore(app, index = index)
        assertEquals(original.coverUri, rescan().ready.single().coverUri)
        media.generation++
        val updated = requireNotNull(rescan().pending.single().known)
        assertEquals(original.identityKey, updated.identityKey)
        assertEquals(original.uri, updated.uri)
        assertFalse(original.coverUri == updated.coverUri)
        media.generation--
        media.bytes++
        assertFalse(original.coverUri == rescan().pending.single().known?.coverUri)
        shadowOf(app).denyPermissions(Manifest.permission.READ_MEDIA_AUDIO)
        assertTrue(runCatching { rescan() }.exceptionOrNull() is IllegalStateException)
    }

    private fun png(width: Int, height: Int): ByteArray {
        val bitmap = Bitmap.createBitmap(width, height, Bitmap.Config.ARGB_8888)
        return ByteArrayOutputStream().use { out ->
            bitmap.eraseColor(android.graphics.Color.BLUE)
            check(bitmap.compress(Bitmap.CompressFormat.PNG, 100, out))
            bitmap.recycle()
            out.toByteArray()
        }
    }

    @Test
    fun anEditedImageChangesOnlyTheArtworkModel() {
        val audio = Uri.parse("content://media/external/audio/media/41?part=a%2Bb")
        val first = LocalAudioScanner.artworkUri(audio, "50.1", albumId = 2)
        assertTrue(first.endsWith("#cloudy-audio-cover:2;v=50.1"))
        assertEquals(audio.toString(), Uri.parse(first).buildUpon().fragment(null).build().toString())
        assertEquals(first, LocalAudioScanner.artworkUri(audio, "50.1", albumId = 2))
        val edited = LocalAudioScanner.artworkUri(audio, "50.2", albumId = 2)
        misses.record(first)
        assertFalse(misses.contains(edited))
        val folder = Uri.parse("content://synthetic/document/a%2Fb%20c.jpg?name=x%2By;v=2")
        val withFolder = LocalAudioScanner.artworkUri(audio, "50.2", folder)
        assertEquals(folder.toString(), Uri.parse(withFolder).fragment!!.substringAfter(":folder:"))
        assertFalse(withFolder == LocalAudioScanner.artworkUri(audio, "50.3", folder))
        assertFalse(withFolder == LocalAudioScanner.artworkUri(audio, "50.2"))
    }

    @Test
    fun aLargeSourceDecodesToTheRowTargetAndStillSupportsPaletteSampling() = runBlocking {
        val bytes = png(3072, 2048)
        val result = resolveArtwork(key, misses, { null }, { bytes }, null, 128)
        assertEquals(192, result.width)
        assertEquals(128, result.height)
        assertEquals(android.graphics.Color.BLUE, result.getPixel(0, 0))
        assertEquals(Color.Blue, averageColor(BitmapDrawable(RuntimeEnvironment.getApplication().resources, result)))
        assertFalse(misses.contains(key))
        println("synthetic PNG 3072x2048 target=128 decoded=${result.width}x${result.height} byteCount=${result.byteCount}")
    }

    @Test
    fun anOversizedThumbnailIsBoundedWithoutOpeningTheAudio() = runBlocking {
        val image = Bitmap.createBitmap(1024, 1024, Bitmap.Config.ARGB_8888)
        val result = resolveArtwork(key, misses, { image }, { error("unexpected read") }, null, 128)
        assertEquals(128, result.width)
        assertEquals(128, result.height)
        assertFalse(misses.contains(key))
    }

    @Test
    fun onlyAConfirmedAbsenceIsRememberedAcrossSizes() = runBlocking {
        var reads = 0
        for (side in listOf(128, 320, 768)) {
            val result = runCatching {
                resolveArtwork(key, misses, { throw FileNotFoundException() }, { reads++; null }, null, side)
            }
            assertTrue(result.exceptionOrNull() is IOException)
        }
        assertTrue(misses.contains(key))
        assertEquals(1, reads)
    }

    @Test
    fun permissionChangesProviderErrorsAndDamagedTagsAreRetryable() = runBlocking {
        val denied = runCatching { resolveArtwork(key, misses, { throw SecurityException() }, { null }, null, 128) }
        assertTrue(denied.exceptionOrNull() is SecurityException)
        val badTag = runCatching { resolveArtwork(key, misses, { null }, { error("bad tag") }, null, 128) }
        assertTrue(badTag.exceptionOrNull() is IllegalStateException)
        val offline = runCatching { resolveArtwork(key, misses, { throw IOException("offline") }, { null }, null, 128) }
        assertEquals("offline", offline.exceptionOrNull()?.message)
        assertFalse(misses.contains(key))
        val bitmap = Bitmap.createBitmap(1, 1, Bitmap.Config.ARGB_8888)
        assertTrue(bitmap === resolveArtwork(key, misses, { bitmap }, { error("thumbnail available") }, null, 128))
    }

    @Test
    fun cancellationNeverStartsTheNextStageOrRecordsAMiss() = runBlocking {
        var reads = 0
        val result = runCatching {
            resolveArtwork(key, misses, { throw CancellationException() }, { reads++; null }, null, 128)
        }
        assertTrue(result.exceptionOrNull() is CancellationException)
        assertEquals(0, reads)
        assertFalse(misses.contains(key))
    }

    @Test
    fun truncatedAndCorruptImagesDoNotPoisonTheCacheOrBlockAFolderPicture() = runBlocking {
        val bytes = png(120, 120)
        for (bad in listOf(bytes.copyOf(16), byteArrayOf(0, 1, 2, 3))) {
            val result = runCatching { resolveArtwork(key, misses, { null }, { bad }, null, 128) }
            assertTrue(result.isFailure)
            assertFalse(misses.contains(key))
            val recovered = resolveArtwork(key, misses, { null }, { bad }, { ImageDecoder.createSource(ByteBuffer.wrap(bytes)) }, 128)
            assertEquals(120, recovered.width)
        }
    }
}
