package com.markio520.cloudymusic

import com.markio520.cloudymusic.data.ExternalAudioCopies
import java.io.File
import org.junit.Assert.*
import org.junit.Rule
import org.junit.Test
import org.junit.rules.TemporaryFolder

class PolishMainCopyTest {
    @get:Rule val tmp = TemporaryFolder()

    @Test fun emptyAndInterruptedCopiesAreNotReused() {
        val dir = tmp.newFolder("cache")
        val copies = ExternalAudioCopies(dir, 128L)
        val uri = "content://fixture/a"
        val body = ByteArray(96) { it.toByte() }
        assertNull(copies.copy(uri, "空.flac") { byteArrayOf().inputStream() })
        assertNull(copies.copy(uri, "失效.flac") { throw SecurityException("permission expired") })
        assertTrue(dir.listFiles().orEmpty().isEmpty())
        val first = checkNotNull(copies.copy(uri, "文件.flac") { body.inputStream() })
        val interrupted = File(first.parentFile, "audio.part")
        check(first.renameTo(interrupted))
        val retried = checkNotNull(copies.copy(uri, "文件.flac") { body.inputStream() })
        assertArrayEquals(body, retried.readBytes())
        assertFalse(interrupted.exists())
        assertEquals(retried, copies.copy(uri, "文件.flac") { error("must reuse completed copy") })
    }
}
