package com.markio520.cloudymusic.ui

import android.app.Application
import android.graphics.Bitmap
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableLongStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.TextMeasurer
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.rememberTextMeasurer
import androidx.compose.ui.unit.Constraints
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.markio520.cloudymusic.core.LyricLine
import com.markio520.cloudymusic.core.LyricWord
import com.markio520.cloudymusic.model.KaraokeStyle
import com.markio520.cloudymusic.model.LyricDisplayMode
import com.markio520.cloudymusic.model.LyricMotionConfig
import com.markio520.cloudymusic.model.LyricMotionMode
import com.markio520.cloudymusic.model.LyricMotionStyle
import com.markio520.cloudymusic.ui.player.LyricGlyphs
import com.markio520.cloudymusic.ui.player.LyricMotionList
import com.markio520.cloudymusic.ui.player.LyricMotionSource
import com.markio520.cloudymusic.ui.player.LyricMotionState
import com.markio520.cloudymusic.ui.player.lyricText
import com.markio520.cloudymusic.ui.player.rememberLyricMotion
import kotlin.math.abs
import org.junit.Assert.assertArrayEquals
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.Shadows.shadowOf
import org.robolectric.annotation.Config

/** The clock, the layout and the drawing of the lyric styles, by themselves. */
@RunWith(RobolectricTestRunner::class)
@Config(sdk = [35], application = Application::class, qualifiers = "zh-rCN-w360dp-h560dp-port-mdpi")
class LyricMotionEngineTest {
    private val screen = ComposeScreen()
    @get:Rule val rules = screen.rules
    private val compose = screen.compose
    private lateinit var state: LyricMotionState
    private var config by mutableStateOf(LyricMotionConfig(LyricMotionStyle.SOFT_BAND, KaraokeStyle.LARGE, LyricMotionMode.FULL))
    private var playing by mutableStateOf(false)
    private var speed by mutableStateOf(1f)
    private var report by mutableLongStateOf(0L)
    private var media = 0.0
    private var since = 0L

    private fun idle() = shadowOf(android.os.Looper.getMainLooper()).idle()

    private fun frame(ms: Long = 16) {
        if (playing) {
            media += ms * speed
            since += ms
            if (since >= 60) { since = 0; report = media.toLong() }
        }
        idle()
        compose.mainClock.advanceTimeBy(ms, ignoreFrameDuration = true)
        idle()
    }

    private fun open(lines: List<LyricLine> = previewLines, at: Long = 0) {
        report = at
        media = at.toDouble()
        compose.setContent {
            val source = LyricMotionSource(config, playing, speed) { report }
            state = rememberLyricMotion(lines, source)
            Box(Modifier.fillMaxSize().background(Color(0xFF20304A))) {
                LyricMotionList(
                    lines, source, rememberLazyListState(), false, LyricDisplayMode.BILINGUAL,
                    TextStyle(fontSize = 24.sp, lineHeight = 34.sp, fontWeight = FontWeight.Bold), TextStyle(fontSize = 14.sp),
                    Color.White, null, false, false, 14.dp, Brush.verticalGradient(listOf(Color.Black, Color.Black)), {}, {}, {},
                    state = state,
                )
            }
        }
        screen.settle()
        compose.mainClock.autoAdvance = false
        repeat(4) { frame() }
    }

    private val styles = LyricMotionStyle.entries - LyricMotionStyle.CLASSIC

    /** Uneven steps, and three speeds: the media time shown stays by the player's and never goes back. */
    @Test
    fun theClockFollowsThePlayerAtAnySpeed() {
        open()
        for (rate in listOf(0.5f, 1f, 2f)) {
            speed = rate
            report = 300; media = 300.0; since = 0
            repeat(20) { frame() }
            playing = true
            repeat(3) { frame() }
            var last = state.pos
            var k = 0
            while (media < 12_000) {
                frame(longArrayOf(16, 16, 33, 8, 50, 16, 11)[k++ % 7])
                assertTrue("back at $media", state.pos >= last)
                last = state.pos
                val moving = state.track.next(config, state.pos).moving
                if (moving) assertEquals("$rate× at $media", media, state.pos.toDouble(), 70.0 * rate)
            }
            playing = false
            repeat(3) { frame() }
        }
    }

    /** No frame is asked for in a rest, after a pause, or once the song's last word is over. */
    @Test
    fun framesStopWhereNothingMoves() {
        open()
        for (style in styles) {
            config = config.copy(style = style)
            report = 200; media = 200.0
            repeat(30) { frame() }
            playing = true
            // Before the first line, though the reports come in.
            frame(); frame()
            var before = state.frames
            repeat(30) { frame() }
            assertTrue("$style intro: ${state.frames - before}", state.frames - before <= 1)
            repeat(40) { frame() }
            assertTrue("$style sings", state.frames - before > 25)
            playing = false
            frame(); frame()
            before = state.frames
            repeat(60) { frame() }
            assertEquals("$style paused", before, state.frames)
            // 尾声: the last word has gone out by 15.5 s and 700 ms.
            report = 16_400; media = 16_400.0
            playing = true
            repeat(30) { frame() }
            before = state.frames
            repeat(120) { frame() }
            assertEquals("$style over", before, state.frames)
            playing = false
            frame()
        }
    }

    /** The gap between two words is a rest too: 台 ends at 4220, the next line begins at 4800. */
    @Test
    fun aRestBetweenLinesSleepsAndWakesOnTime() {
        config = config.copy(style = LyricMotionStyle.LINE_WAVE)
        open(at = 4_300)
        playing = true
        frame(); frame()
        val before = state.frames
        while (media < 4_770) frame()
        assertTrue("${state.frames - before}", state.frames - before <= 1)
        while (media < 4_860) frame()
        assertEquals(1, state.frame.line)
        assertTrue(state.frames - before in 3..8)
    }

    /** A player that stands still for data takes the lyrics no farther than a quarter second, and no frames. */
    @Test
    fun aStallHoldsTheLyrics() {
        open(at = 2_700)
        playing = true
        repeat(10) { frame() }
        val said = report
        repeat(40) { idle(); compose.mainClock.advanceTimeBy(16, ignoreFrameDuration = true); idle() }
        assertTrue("${state.pos} of $said", state.pos in said..said + 400)
        val before = state.frames
        repeat(40) { idle(); compose.mainClock.advanceTimeBy(16, ignoreFrameDuration = true); idle() }
        assertEquals(before, state.frames)
    }

    private fun picture(): Bitmap {
        System.setProperty("robolectric.pixelCopyRenderMode", "hardware")
        val window = compose.activity.window
        val out = Bitmap.createBitmap(window.decorView.width, window.decorView.height, Bitmap.Config.ARGB_8888)
        android.view.PixelCopy.request(window, out, {}, android.os.Handler(android.os.Looper.getMainLooper()))
        idle()
        return out
    }

    /** Played up to a moment, sought to from before and from after it: the same picture, to the pixel. */
    @Test
    fun playingAndSeekingShowTheSame() {
        open()
        for (style in styles) {
            config = config.copy(style = style)
            frame()
            for (at in longArrayOf(1_000, 3_400, 4_400, 4_920, 6_700, 7_300, 11_000, 14_500)) {
                fun shot(vararg by: Long): Bitmap {
                    for (ms in by) {
                        compose.runOnUiThread { state.show(ms, jump = false) }
                        idle()
                        compose.mainClock.advanceTimeBy(16, ignoreFrameDuration = true)
                        idle()
                    }
                    return picture()
                }
                val played = shot(*LongArray(20) { at - 19 * 16 + it * 16 })
                val back = shot(15_000, at)
                val ahead = shot(0, at)
                assertTrue("$style back to $at", played.sameAs(back))
                assertTrue("$style ahead to $at", played.sameAs(ahead))
            }
        }
    }

    /** A line's text is laid out once, whatever moves. */
    @Test
    fun nothingIsLaidOutAgain() {
        open()
        for (style in styles) {
            config = config.copy(style = style)
            report = 0; media = 0.0
            repeat(30) { frame() }
            playing = true
            while (media < 15_800) frame(33)
            playing = false
            frame()
        }
        assertEquals("texts laid out", previewLines.size, state.layouts)
    }

    private fun glyphs(line: LyricLine, width: Int = 1_000): LyricGlyphs {
        lateinit var measurer: TextMeasurer
        compose.setContent { measurer = rememberTextMeasurer() }
        compose.waitForIdle()
        val text = lyricText(line, LyricDisplayMode.ORIGINAL)
        return LyricGlyphs(text, measurer.measure(text.main, TextStyle(fontSize = 24.sp, textDirection = androidx.compose.ui.text.style.TextDirection.Content), constraints = Constraints.fixedWidth(width)), null, 0f)
    }

    private fun words(vararg text: String) =
        LyricLine(0, text.size * 100L, text.joinToString("").trim(), timed = true, words = text.mapIndexed { i, t -> LyricWord(t, i * 100L, i * 100L + 100) })

    @Test
    fun wordsTakeWholeCharactersInOrder() {
        // An accent, a skin tone and a joined family split from what they belong to go to the first word whole.
        val g = glyphs(words("Cafe", "\u0301 ", "👩", "\u200D👧", "好"))
        assertEquals(5, g.words)
        assertTrue(!g.mixed && !g.rtl)
        assertTrue(g.width(0) > 0)
        assertEquals(0f, g.width(1), 0f)
        assertTrue(g.width(2) > 0)
        assertEquals(0f, g.width(3), 0f)
        assertTrue(g.left[g.firstPart[4]] >= g.right[g.firstPart[2]] - 0.5f)
        // The space after a word is not its ink.
        assertTrue(g.right[g.firstPart[0]] < g.left[g.firstPart[2]])
    }

    @Test
    fun arabicGoesFromTheRight() {
        val g = glyphs(words("مرحبا ", "يا ", "صديقي"))
        assertTrue(g.rtl && !g.mixed)
        assertTrue(g.left[g.firstPart[0]] > g.right[g.firstPart[1]])
        assertTrue(g.left[g.firstPart[1]] > g.right[g.firstPart[2]])
    }

    @Test
    fun bothWaysInOneLineOnlyFill() = assertTrue(glyphs(words("Hello ", "مرحبا ", "again")).mixed)

    @Test
    fun aWrappedWordGoesOnInTheNextRow() {
        val g = glyphs(words("一二三四五六七八九十", "十一"), width = 130)
        assertTrue(g.rows > 1)
        val rows = (g.firstPart[0] until g.firstPart[1]).map { g.row[it] }
        assertArrayEquals(rows.indices.toList().toIntArray(), rows.toIntArray())
        assertTrue(abs(g.width(0) - 10 * 24f) < 12)
    }
}
