package com.markio520.cloudymusic

import com.markio520.cloudymusic.core.LyricLine
import com.markio520.cloudymusic.core.LyricWord
import com.markio520.cloudymusic.data.LyricOffer
import com.markio520.cloudymusic.data.readLyricOffers
import com.markio520.cloudymusic.model.LyricColor
import com.markio520.cloudymusic.model.LyricsUserPrefs
import com.markio520.cloudymusic.model.isCreditLine
import com.markio520.cloudymusic.model.lyricsToLrc
import com.markio520.cloudymusic.model.withoutCredits
import com.markio520.cloudymusic.system.Ringtones
import kotlinx.coroutines.runBlocking
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config

@RunWith(RobolectricTestRunner::class)
@Config(sdk = [35], application = android.app.Application::class)
class Batch3LogicTest {
    private fun line(at: Long, text: String, translation: String = "") =
        LyricLine(at, at + 1000, text, translation = translation, timed = true)

    @Test
    fun creditsAreToldFromSungLines() {
        listOf("作词 : 林夕", "作曲：周杰伦", "词: 方文山", "制作人 : 某", "OP : 某公司", "Lyrics by: someone").forEach {
            assertTrue(it, isCreditLine(it))
        }
        listOf("故事的小黄花", "他说：再见", "词不达意: 的夜", "词不达意", ": 开头就是冒号", "").forEach { assertFalse(it, isCreditLine(it)) }
    }

    @Test
    fun lyricsThatAreOnlyCreditsStay() {
        val credits = listOf(line(0, "作词 : 甲"), line(1000, "作曲 : 乙"))
        assertEquals(credits, withoutCredits(credits))
        assertEquals(listOf("唱的"), withoutCredits(credits + line(2000, "唱的")).map { it.text })
    }

    @Test
    fun exportedLrcCarriesTheOffsetAndTranslations() {
        val lrc = lyricsToLrc(listOf(line(500, "first"), line(61_230, "second", "第二句")), false, 1000L, "歌", "手")
        assertEquals("[ti:歌]\n[ar:手]\n[00:00.00]first\n[01:00.23]second\n[01:00.23]第二句\n", lrc)
        assertEquals("a\n", lyricsToLrc(listOf(line(0, "a")), true, 0L, "歌", "手"))
    }

    @Test
    fun newLyricSettingsAreKept() {
        val prefs = LyricsUserPrefs(wholeLine = true, blurOthers = true, hideCredits = true, color = LyricColor.BLUE)
        assertEquals(prefs, LyricsUserPrefs.fromJson(prefs.toJson()))
        assertEquals(LyricColor.WHITE, LyricsUserPrefs.fromJson("""{"color":"?"}""").color)
    }

    @Test
    fun versionsDropEmptyRepeatedAndUnreadableOnes() = runBlocking {
        val offers = listOf(
            LyricOffer("a", "内嵌歌词") { "one" },
            LyricOffer("b", "在线") { "" },
            LyricOffer("c", "在线") { "one " },
            LyricOffer("d", "在线") { "unreadable" },
            LyricOffer("e", "在线") { "words" },
        )
        val versions = readLyricOffers(offers) { text ->
            when (text.trim()) {
                "unreadable" -> emptyList()
                "words" -> listOf(LyricLine(0, 1, "x", "译", words = listOf(LyricWord("x", 0, 1)), timed = true))
                else -> listOf(line(0, text))
            }
        }
        assertEquals(listOf("a", "e"), versions.map { it.title })
        assertEquals(listOf(false, true), versions.map { it.byWord })
        assertEquals(listOf(false, true), versions.map { it.translated })
        assertEquals(listOf("one", "x\n译"), versions.map { it.preview })
        assertEquals("words", versions.last().text)
    }

    @Test
    fun ringtoneFileNamesAreSafe() {
        assertEquals("手 - a_b.flac", Ringtones.fileName("a/b", "手", "flac"))
        assertEquals("Cloudy", Ringtones.fileName("", "", ""))
    }

    /** The system's media store, down to what copying a ringtone needs. */
    class FakeMedia : android.content.ContentProvider() {
        val rows = linkedMapOf<Long, MutableList<android.content.ContentValues>>()

        /** The last value written. Read by name: the unit tests compile against a small ContentValues of their own. */
        fun value(id: Long, key: String): Any? = rows.getValue(id).reversed().firstNotNullOfOrNull {
            it.javaClass.getMethod("get", String::class.java).invoke(it, key)
        }
        fun file(id: Long) = java.io.File(context!!.cacheDir, "media-$id")
        override fun onCreate() = true
        override fun insert(uri: android.net.Uri, values: android.content.ContentValues?): android.net.Uri {
            val id = rows.size + 1L
            rows[id] = mutableListOf(values!!)
            return android.content.ContentUris.withAppendedId(uri, id)
        }
        override fun openFile(uri: android.net.Uri, mode: String): android.os.ParcelFileDescriptor =
            android.os.ParcelFileDescriptor.open(
                file(android.content.ContentUris.parseId(uri)),
                android.os.ParcelFileDescriptor.MODE_CREATE or android.os.ParcelFileDescriptor.MODE_READ_WRITE,
            )
        override fun update(uri: android.net.Uri, values: android.content.ContentValues?, s: String?, a: Array<out String>?): Int {
            rows.getValue(android.content.ContentUris.parseId(uri)).add(values!!)
            return 1
        }
        override fun delete(uri: android.net.Uri, s: String?, a: Array<out String>?) = 0
        override fun query(u: android.net.Uri, p: Array<out String>?, s: String?, a: Array<out String>?, o: String?): android.database.Cursor? = null
        override fun getType(uri: android.net.Uri): String? = null
    }

    @Test
    fun theRingtoneIsACopyInTheSystemsOwnFolder() {
        val context = androidx.test.core.app.ApplicationProvider.getApplicationContext<android.app.Application>()
        val media = org.robolectric.Robolectric.buildContentProvider(FakeMedia::class.java).create("media").get()
        val source = java.io.File(context.cacheDir, "song.flac").apply { writeText("audio") }

        val uri = Ringtones.copy(context, source.path, "歌", "手", com.markio520.cloudymusic.system.RingtoneKind.ALARM)

        assertEquals("content://media/external/audio/media/1", uri.toString())
        assertEquals("手 - 歌.flac", media.value(1L, "_display_name"))
        assertEquals("Alarms/Cloudy", media.value(1L, "relative_path"))
        assertEquals(1, media.value(1L, "is_alarm"))
        assertEquals(0, media.value(1L, "is_music"))
        assertEquals(0, media.value(1L, "is_pending"))
        assertEquals("audio", media.file(1L).readText())
    }
}
