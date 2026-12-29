package com.markio520.cloudymusic

import android.app.Application
import android.content.ClipData
import android.content.Intent
import android.net.Uri
import com.markio520.cloudymusic.data.ExternalAudioCopies
import com.markio520.cloudymusic.data.ExternalKind
import com.markio520.cloudymusic.data.externalKind
import com.markio520.cloudymusic.data.externalUris
import com.markio520.cloudymusic.data.isForeignFile
import com.markio520.cloudymusic.model.TrackItem
import com.markio520.cloudymusic.playback.PlaybackUiState
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.rules.TemporaryFolder
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config
import java.io.File
import java.io.IOException
import java.io.InputStream
import java.nio.file.Files

@RunWith(RobolectricTestRunner::class)
@Config(sdk = [35], application = Application::class)
class ExternalFilesTest {
    @get:Rule val temp = TemporaryFolder()

    private fun kind(name: String, mime: String = "application/octet-stream", head: String = "") =
        externalKind(name, mime, head.toByteArray(Charsets.ISO_8859_1))

    @Test
    fun nameThenBytesThenTypeDecide() {
        assertEquals(ExternalKind.PLAYLIST, kind("我的歌单.M3U8"))
        assertEquals(ExternalKind.PLAYLIST, kind("歌单.XLSX"))
        assertEquals(ExternalKind.PLAYLIST, kind("12", com.markio520.cloudymusic.data.XLSX_MIME))
        assertEquals(ExternalKind.PLAYLIST, kind("本地歌单.txt", "text/plain"))
        assertEquals(ExternalKind.PLAYLIST, kind("1000012345", "text/plain", "\u00EF\u00BB\u00BF#EXTM3U\n"))
        assertEquals(ExternalKind.AUDIO, kind("1000012345", head = "ID3\u0004"))
        assertEquals(ExternalKind.AUDIO, kind("无扩展名", head = "\u0000\u0000\u0000\u0020ftypM4A "))
        assertEquals(ExternalKind.AUDIO, kind("歌.flac", "text/plain"))
        assertEquals(ExternalKind.PLAYLIST, kind("list", "text/csv; charset=utf-8", "歌名"))
        assertEquals(ExternalKind.UNKNOWN, kind("报告.pdf", "application/octet-stream", "%PDF-1.7"))
        assertEquals(ExternalKind.UNKNOWN, kind("", "text/plain", "你好"))
    }

    @Test
    fun everyFileIsTakenOnce() {
        val a = Uri.parse("content://a/1")
        val b = Uri.parse("content://a/2")
        val c = Uri.parse("content://a/3")
        assertEquals(listOf(a), externalUris(Intent(Intent.ACTION_VIEW, a)))
        val one = Intent(Intent.ACTION_SEND).putExtra(Intent.EXTRA_STREAM, a).apply { clipData = ClipData.newRawUri("", a) }
        assertEquals(listOf(a), externalUris(one))
        val many = Intent(Intent.ACTION_SEND_MULTIPLE).putParcelableArrayListExtra(Intent.EXTRA_STREAM, arrayListOf(a, b))
        many.clipData = ClipData.newRawUri("", b).apply { addItem(ClipData.Item(c)) }
        assertEquals(listOf(a, b, c), externalUris(many))
        assertTrue(externalUris(Intent(Intent.ACTION_SEND)).isEmpty())
    }

    @Test
    fun copiesAreReusedLimitedAndPruned() {
        val dir = temp.newFolder("copies")
        val copies = ExternalAudioCopies(dir, limitBytes = 1500)
        fun open(size: Int): () -> InputStream = { ByteArray(size).inputStream() }
        val first = copies.copy("content://a/1", "a/b:歌.mp3", open(1000))!!
        assertEquals("a_b_歌.mp3", first.name)
        assertEquals(first, copies.copy("content://a/1", "x.mp3") { error("不该再读") })
        assertNull("超过总量", copies.copy("content://a/2", "b.mp3", open(1000)))
        assertNull("读到一半断了", copies.copy("content://a/3", "c.mp3") { object : InputStream() { override fun read(): Int = throw IOException() } })
        assertEquals("失败的不留残件", 1, dir.listFiles()!!.size)
        val second = copies.copy("content://a/4", "d.mp3", open(400))
        assertNotNull(second)
        copies.prune(setOf(Uri.fromFile(first).toString()))
        assertTrue(first.exists())
        assertFalse(second!!.exists())
    }

    @Test
    fun cacheCleanupKeepsCurrentQueueAndImportedTracks() {
        val copies = ExternalAudioCopies(temp.newFolder("external_audio"))
        fun song(id: String): TrackItem {
            val file = copies.copy(id, "$id.mp3") { ByteArray(100).inputStream() }!!
            return TrackItem(identityKey = id, title = id, artist = "测试", uri = Uri.fromFile(file).toString())
        }
        val playing = song("playing")
        val queued = song("queued")
        val saved = song("saved")
        val expired = song("expired")
        assertEquals(400L, copies.size())
        copies.prune(listOf(saved), PlaybackUiState(currentTrack = playing, queue = listOf(queued)))
        assertEquals(300L, copies.size())
        for (track in listOf(playing, queued, saved)) assertTrue(File(Uri.parse(track.uri).path!!).isFile)
        assertFalse(File(Uri.parse(expired.uri).path!!).exists())
    }

    @Test
    fun ownFilesAreRefusedOnEveryVolume() {
        val storage = temp.newFolder("storage")
        val inner = File(temp.root, "data/app").apply { mkdirs() }
        val outer = File(storage, "emulated/0/Android/data/app").apply { mkdirs() }
        val card = File(storage, "SD-1/Android/media/app").apply { mkdirs() }
        val own = listOf(inner, outer, card)
        fun file(dir: File) = File(dir, "a.mp3").apply { parentFile!!.mkdirs(); writeText("x") }
        fun accepts(file: File) = isForeignFile(file, own, listOf(storage))
        assertTrue(accepts(file(File(storage, "emulated/0/Music"))))
        assertFalse(accepts(file(inner)))
        assertFalse(accepts(file(outer)))
        assertFalse(accepts(file(card)))
        val link = File(storage, "emulated/0/Music/link.mp3")
        val target = file(File(outer, "files")).toPath()
        val createdLink = try {
            Files.createSymbolicLink(link.toPath(), target)
            true
        } catch (_: java.nio.file.FileSystemException) {
            false
        }
        if (createdLink) {
            assertFalse("符号链接", accepts(link))
        }
        assertFalse(accepts(File(storage, "emulated/0/Music/../Android/data/app/a.mp3")))
    }
}
