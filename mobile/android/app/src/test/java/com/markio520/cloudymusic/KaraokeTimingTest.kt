package com.markio520.cloudymusic

import com.markio520.cloudymusic.core.LyricLine
import com.markio520.cloudymusic.core.LyricWord
import com.markio520.cloudymusic.model.KaraokeStyle
import com.markio520.cloudymusic.model.LyricsUserPrefs
import com.markio520.cloudymusic.model.effectiveLyricPositionMs
import com.markio520.cloudymusic.ui.player.KaraokeTiming
import com.markio520.cloudymusic.ui.player.KaraokeUnit
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNotEquals
import org.junit.Assert.assertTrue
import org.junit.Test

class KaraokeTimingTest {

    @Test
    fun plainLrcLineIsDividedEvenlyByCharacterCount() {
        val line = LyricLine(startMs = 1_000L, endMs = 3_000L, text = "穿过一整片")
        val units = KaraokeTiming.units(line, nextStartMs = 3_000L)
        assertEquals(listOf("穿", "过", "一", "整", "片"), units.map { it.text })
        assertEquals(listOf(1_000L, 1_400L, 1_800L, 2_200L, 2_600L), units.map { it.startMs })
        assertEquals(listOf(1_400L, 1_800L, 2_200L, 2_600L, 3_000L), units.map { it.endMs })
    }

    @Test
    fun plainLrcUsesNextLineStartWhenEndIsUnknownAndCapsLongInterludes() {
        // No own end: the next line's start bounds the estimate.
        val noEnd = LyricLine(startMs = 0L, endMs = 0L, text = "沉默的云")
        assertEquals(listOf(0L, 500L, 1_000L, 1_500L), KaraokeTiming.units(noEnd, nextStartMs = 2_000L).map { it.startMs })

        // A 20 s gap must not stretch four characters to 5 s each.
        val longGap = LyricLine(startMs = 0L, endMs = 20_000L, text = "夜航星啊")
        val capped = KaraokeTiming.units(longGap, nextStartMs = 20_000L)
        assertEquals(KaraokeTiming.MAX_PER_UNIT_MS, capped.first().endMs - capped.first().startMs)
        assertEquals(4 * KaraokeTiming.MAX_PER_UNIT_MS, capped.last().endMs)

        // Neither end nor next line: fixed fallback per character.
        val lonely = LyricLine(startMs = 500L, endMs = 0L, text = "归途")
        assertEquals(listOf(500L, 800L), KaraokeTiming.units(lonely, nextStartMs = null).map { it.startMs })
    }

    @Test
    fun wordTimelineIsSplitEvenlyInsideEachWord() {
        val line = LyricLine(
            startMs = 0L,
            endMs = 1_000L,
            text = "夜航星",
            timed = true,
            words = listOf(LyricWord("夜航", 0L, 400L), LyricWord("星", 400L, 1_000L)),
        )
        val units = KaraokeTiming.units(line, nextStartMs = 5_000L)
        assertEquals(
            listOf(KaraokeUnit("夜", 0L, 200L), KaraokeUnit("航", 200L, 400L), KaraokeUnit("星", 400L, 1_000L)),
            units,
        )
    }

    @Test
    fun latinWordsStayWholeAndSpacesAreNotTimed() {
        assertEquals(listOf("Hello", " ", "world", "，", "it's", " ", "我"), KaraokeTiming.splitUnits("  Hello   world，it's 我 "))

        val line = LyricLine(startMs = 0L, endMs = 900L, text = "Hello world 啊")
        val units = KaraokeTiming.units(line, nextStartMs = 900L)
        val sung = units.filterNot { it.isSpace }
        assertEquals(listOf("Hello", "world", "啊"), sung.map { it.text })
        assertEquals(listOf(0L, 300L, 600L), sung.map { it.startMs })
        units.filter { it.isSpace }.forEach { assertEquals(it.startMs, it.endMs) }

        // Word timeline with explicit spaces keeps a single space between words.
        val yrc = LyricLine(
            startMs = 0L, endMs = 800L, text = "fly away",
            words = listOf(LyricWord("fly ", 0L, 400L), LyricWord("away", 400L, 800L)),
        )
        assertEquals(listOf("fly", " ", "away"), KaraokeTiming.units(yrc).map { it.text })
    }

    @Test
    fun popInProgressUsesTwoHundredMillisecondsWithCubicEaseOut() {
        val unit = KaraokeUnit("云", 1_000L, 1_400L)
        assertEquals(0f, KaraokeTiming.appearProgress(unit, 900L), 0f)
        assertEquals(0f, KaraokeTiming.appearProgress(unit, 1_000L), 0f)
        assertEquals(0.5f, KaraokeTiming.appearProgress(unit, 1_100L), 1e-6f)
        assertEquals(1f, KaraokeTiming.appearProgress(unit, 1_200L), 0f)
        assertEquals(1f, KaraokeTiming.appearProgress(unit, 9_999L), 0f)
        assertEquals(0f, KaraokeTiming.easeOutCubic(0f), 0f)
        assertEquals(0.875f, KaraokeTiming.easeOutCubic(0.5f), 1e-6f)
        assertEquals(1f, KaraokeTiming.easeOutCubic(1f), 0f)
        assertEquals(1.6f, KaraokeTiming.popStartScale(1f), 1e-6f)
        assertEquals(1f, KaraokeTiming.popStartScale(0f), 1e-6f)
    }

    @Test
    fun sungLineFadesOutOverHalfASecondOnlyWhenThereIsAGap() {
        val line = LyricLine(
            startMs = 0L, endMs = 1_000L, text = "星光",
            words = listOf(LyricWord("星", 0L, 500L), LyricWord("光", 500L, 1_000L)),
        )
        val units = KaraokeTiming.units(line, 3_000L)
        assertEquals(1f, KaraokeTiming.lineAlpha(line, units, 3_000L, 900L), 0f)
        assertEquals(1f, KaraokeTiming.lineAlpha(line, units, 3_000L, 1_000L), 0f)
        assertEquals(0.5f, KaraokeTiming.lineAlpha(line, units, 3_000L, 1_250L), 1e-6f)
        assertEquals(0f, KaraokeTiming.lineAlpha(line, units, 3_000L, 1_600L), 0f)

        // Plain LRC whose end is the next line's start: the next line replaces it, no fade.
        val lrc = LyricLine(startMs = 0L, endMs = 2_000L, text = "归途")
        val lrcUnits = KaraokeTiming.units(lrc, 2_000L)
        assertEquals(1f, KaraokeTiming.lineAlpha(lrc, lrcUnits, 2_000L, 1_999L), 0f)
    }

    @Test
    fun sizeAndTiltArePseudoRandomButDeterministicAndBounded() {
        val seed = 12_345L
        val sizes = (0 until 400).map { KaraokeTiming.sizeFactor(seed, it, 1f) }
        val tilts = (0 until 400).map { KaraokeTiming.tiltDegrees(seed, it, 1f) }
        assertTrue(sizes.all { it in KaraokeTiming.MIN_SIZE_FACTOR..KaraokeTiming.MAX_SIZE_FACTOR })
        assertTrue(tilts.all { it in -KaraokeTiming.MAX_TILT_DEG..KaraokeTiming.MAX_TILT_DEG })
        // Spread: both smaller and larger than 1, both directions of tilt.
        assertTrue(sizes.any { it < 0.9f } && sizes.any { it > 1.2f })
        assertTrue(tilts.any { it < -3f } && tilts.any { it > 3f })
        // Same input → same output; different line seed → different pattern.
        assertEquals(sizes, (0 until 400).map { KaraokeTiming.sizeFactor(seed, it, 1f) })
        assertNotEquals(sizes, (0 until 400).map { KaraokeTiming.sizeFactor(seed + 1, it, 1f) })
        // Intensity scales the jitter; off means plain text.
        assertEquals(1f, KaraokeTiming.sizeFactor(seed, 3, 0f), 0f)
        assertEquals(0f, KaraokeTiming.tiltDegrees(seed, 3, 0f), 0f)
        val half = KaraokeTiming.sizeFactor(seed, 3, 0.5f)
        assertEquals(1f + (sizes[3] - 1f) * 0.5f, half, 1e-5f)
    }

    @Test
    fun lyricOffsetShiftsWhichCharacterIsActive() {
        val line = LyricLine(startMs = 10_000L, endMs = 12_000L, text = "像信号灯")
        val units = KaraokeTiming.units(line, 12_000L)
        fun sungCount(playerMs: Long, offsetMs: Long): Int {
            val pos = effectiveLyricPositionMs(playerMs, offsetMs)
            return units.count { !it.isSpace && pos >= it.startMs }
        }
        assertEquals(1, sungCount(10_100L, 0L))
        // Lyrics 0.5 s later (+500) means the same playback time is 0.5 s further into the line.
        val prefs = LyricsUserPrefs().stepOffsetLater("k")
        assertEquals(2, sungCount(10_100L, prefs.offsetFor("k")))
        assertEquals(0, sungCount(10_100L, LyricsUserPrefs().stepOffsetEarlier("k").offsetFor("k")))
    }

    @Test
    fun karaokeStylePersistsAndDefaultsToLarge() {
        assertEquals(KaraokeStyle.LARGE, LyricsUserPrefs().karaokeStyle)
        assertEquals(KaraokeStyle.LARGE, LyricsUserPrefs.fromJson("""{"fontScale":1.0}""").karaokeStyle)
        val prefs = LyricsUserPrefs().withKaraokeStyle(KaraokeStyle.SMALL)
        assertEquals(prefs, LyricsUserPrefs.fromJson(prefs.toJson()))
        assertEquals(KaraokeStyle.OFF, LyricsUserPrefs.fromJson(LyricsUserPrefs().withKaraokeStyle(KaraokeStyle.OFF).toJson()).karaokeStyle)
    }
}
