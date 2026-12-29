package com.markio520.cloudymusic

import com.markio520.cloudymusic.data.audio.ProAudioManager
import com.markio520.cloudymusic.data.audio.TagDraft
import com.markio520.cloudymusic.data.audio.TagWriteFailure
import com.markio520.cloudymusic.data.audio.replaceTagBytes
import com.markio520.cloudymusic.data.audio.tagExtension
import com.markio520.cloudymusic.model.TrackItem
import java.io.File
import java.io.RandomAccessFile
import org.junit.Assert.assertArrayEquals
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertThrows
import org.junit.Rule
import org.junit.Test
import org.junit.rules.TemporaryFolder

class TrackTagWriterTest {
    @get:Rule val temp = TemporaryFolder()
    private val song = TrackItem("local:k", "原曲", "歌手", "专辑", uri = "content://media/test", format = "MP3",
        lyricsText = "测试", year = 2003, trackNumber = 2, totalTrackCount = 11, discNumber = 3)
    private val draft = TagDraft("新歌名", "新歌手", "", "2025", "4/12")

    @Test fun onlyCompleteLocalMp3AndFlacMayBeWritten() {
        assertEquals("mp3", song.tagExtension())
        assertEquals("flac", song.copy(uri = "file:///test.flac", format = "").tagExtension())
        assertNull(song.copy(format = "WAV").tagExtension())
        assertNull(song.copy(endMs = 1234).tagExtension())
        assertNull(song.copy(startMs = 1234).tagExtension())
        assertNull(song.copy(identityKey = "local:k#1", sourceKey = "k#1").tagExtension())
        assertNull(song.copy(sourceId = "remote").tagExtension())
        assertNull(song.copy(uri = "https://example.invalid/a.mp3").tagExtension())
    }

    @Test fun numbersAndMetadataRoundTripWithoutTouchingLyricsOrDisc() {
        assertNull(draft.error())
        assertNotNull(draft.copy(title = " ").error())
        assertNotNull(draft.copy(year = "xyz").error())
        for (bad in listOf("3/1", "-3", "0", "3/", "a/3", "3/4/5")) assertNotNull(draft.copy(number = bad).error())
        val edited = draft.applyTo(song, "file:///cover.jpg")
        assertEquals(song.copy(title = "新歌名", artist = "新歌手", album = "", year = 2025,
            trackNumber = 4, totalTrackCount = 12, coverUri = "file:///cover.jpg"), edited)
    }

    @Test fun localEditsSurviveReloadAndAFileCommitRetiresOnlyWrittenOverrides() {
        val kv = mutableMapOf(ProAudioManager.KEY_TRACK_TAG_OVERRIDES to
            """[{"identityKey":"local:k","genre":"测试流派","customLyricsPath":"demo.lrc"}]""")
        fun manager() = ProAudioManager({ k, fallback -> kv[k] ?: fallback }, { k, v -> kv[k] = v })
        val edited = draft.copy(year = "", number = "").applyTo(song, "file:///cover.jpg")
        manager().saveEditedTags(edited, fileWritten = false, newCover = true)
        assertEquals(edited, manager().applyTagOverrides(listOf(song)).single())
        manager().saveEditedTags(edited, fileWritten = true, newCover = true)
        assertEquals(song, manager().applyTagOverrides(listOf(song)).single())
        assertEquals("demo.lrc", manager().getTagOverride(song.identityKey)?.customLyricsPath)
        assertEquals("测试流派", manager().getTagOverride(song.identityKey)?.genre)
    }

    private fun commit(file: File, backup: File, edited: File) {
        RandomAccessFile(file, "rw").use { replaceTagBytes(it.channel, it.channel, backup, edited) }
    }

    @Test fun verifiedCommitGrowsAndShrinksWithoutLeavingATail() {
        val original = temp.newFile().apply { writeBytes(ByteArray(24) { 3 }) }
        for (size in listOf(160_000, 8)) {
            val backup = original.copyTo(temp.newFile(), overwrite = true)
            val next = temp.newFile().apply { writeBytes(ByteArray(size) { (it % 89).toByte() }) }
            commit(original, backup, next)
            assertArrayEquals(next.readBytes(), original.readBytes())
        }
    }

    @Test fun staleBackupOrEmptyOutputCannotOverwriteTheDocument() {
        val original = temp.newFile().apply { writeText("changed") }
        val backup = temp.newFile().apply { writeText("initial") }
        val edited = temp.newFile().apply { writeText("new") }
        assertThrows(TagWriteFailure::class.java) { commit(original, backup, edited) }
        original.copyTo(backup, overwrite = true)
        edited.writeText("")
        assertThrows(TagWriteFailure::class.java) { commit(original, backup, edited) }
        assertEquals("changed", original.readText())
    }
}
