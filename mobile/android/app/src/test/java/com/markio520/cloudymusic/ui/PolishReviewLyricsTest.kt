package com.markio520.cloudymusic.ui

import android.app.Application
import androidx.compose.runtime.State
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import com.markio520.cloudymusic.core.LyricLine
import com.markio520.cloudymusic.core.LyricWord
import com.markio520.cloudymusic.ui.player.KaraokeTiming
import com.markio520.cloudymusic.ui.player.rememberSmoothLyricPosition
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config

@RunWith(RobolectricTestRunner::class)
@Config(sdk = [35], application = Application::class)
class PolishReviewLyricsTest {
    private val screen = ComposeScreen()
    @get:Rule val rules = screen.rules
    private val compose = screen.compose
    private var reported by mutableStateOf(1000L)
    private var playing by mutableStateOf(true)
    private lateinit var shown: State<Long>

    private fun start() {
        compose.mainClock.autoAdvance = false
        compose.setContent { shown = rememberSmoothLyricPosition({ reported }, playing, 1f) }
        advance(64L)
    }

    private fun advance(ms: Long): Long {
        screen.settle()
        compose.mainClock.advanceTimeBy(ms)
        screen.settle()
        println("clock +$ms playing=$playing reported=$reported shown=${shown.value}")
        return shown.value
    }

    @Test
    fun correctionsCannotExtendTheStallLimit() {
        start()
        assertEquals(1400L, advance(960L))
        // The smoothed clock is now 80 ms ahead of the latest report.
        compose.runOnIdle { reported = 1320L }
        val early = advance(48L)
        assertTrue("small correction jumped backwards: $early", early >= 1400L)
        val stalled = advance(960L)
        assertTrue("shown=$stalled, latest=$reported", stalled in early..(reported + 400L))
        assertEquals(stalled, advance(960L))
    }

    @Test
    fun pauseAndSeekOverrideInterpolationThenResumeFromTheNewPosition() {
        start()
        assertTrue(advance(128L) > reported)
        compose.runOnIdle { playing = false }
        assertEquals(1000L, advance(96L))
        compose.runOnIdle { reported = 12000L }
        assertEquals(12000L, advance(800L))
        compose.runOnIdle { playing = true }
        assertTrue(advance(192L) in 12001L..12400L)
        compose.runOnIdle { reported = 500L }
        assertTrue(advance(64L) in 500L..600L)
        compose.runOnIdle { reported = 24000L }
        assertTrue(advance(64L) in 24000L..24100L)
    }

    @Test
    fun mixedTextKeepsLatinRunsAccentsEmojiAndPunctuation() {
        val text = "  Cafe\u0301   it's，云👍🏽👩‍💻！ "
        val expected = listOf("Cafe\u0301", " ", "it's", "，", "云", "👍🏽", "👩‍💻", "！")
        assertEquals(expected, KaraokeTiming.splitUnits(text))
        val units = KaraokeTiming.units(LyricLine(100L, 1500L, text))
        assertEquals(expected, units.map { it.text })
        assertEquals(0L, units[1].endMs - units[1].startMs)
        assertEquals(List(7) { 100L + it * 200L }, units.filterNot { it.isSpace }.map { it.startMs })
    }

    @Test
    fun timedWordDoesNotSpendExtraBeatsOnSkinToneOrJoiners() {
        val text = "风👩🏽‍🚀!"
        val line = LyricLine(200L, 1100L, text, timed = true, words = listOf(LyricWord(text, 200L, 1100L)))
        val units = KaraokeTiming.units(line)
        assertEquals(listOf("风", "👩🏽‍🚀", "!"), units.map { it.text })
        assertEquals(listOf(200L, 500L, 800L), units.map { it.startMs })
        assertEquals(listOf(500L, 800L, 1100L), units.map { it.endMs })
    }
}
