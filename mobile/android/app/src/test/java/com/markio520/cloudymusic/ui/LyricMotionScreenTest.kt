package com.markio520.cloudymusic.ui

import android.app.Application
import androidx.compose.ui.test.assertIsDisplayed
import androidx.compose.ui.test.onAllNodesWithText
import androidx.compose.ui.test.onNodeWithContentDescription
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.click
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performTouchInput
import com.markio520.cloudymusic.core.LyricLine
import com.markio520.cloudymusic.core.LyricWord
import com.markio520.cloudymusic.model.LyricMotionStyle
import com.markio520.cloudymusic.model.LyricsUserPrefs
import com.markio520.cloudymusic.model.PlayerStageStyle
import kotlin.math.abs
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config

/** What the listener does on the player page with a lyric style on: scrolling, seeking, changing the song. */
@RunWith(RobolectricTestRunner::class)
@Config(sdk = [35], application = Application::class, qualifiers = "zh-rCN-w360dp-h720dp-port-mdpi")
class LyricMotionScreenTest {
    private val screen = ComposeScreen()
    @get:Rule val rules = screen.rules
    private val stage = LyricStage(screen)
    private val compose = screen.compose

    private fun song(name: String, count: Int = 40) = List(count) { i ->
        val at = 1_000L + i * 2_000L
        LyricLine(
            at, at + 1_600, "$name$i 句", timed = true,
            words = listOf(LyricWord("$name$i ", at, at + 800), LyricWord("句", at + 800, at + 1_600)),
        )
    }

    private fun top(text: String) = compose.onNodeWithText(text).fetchSemanticsNode().positionInRoot.y
    private fun shown(text: String) = compose.onAllNodesWithText(text).fetchSemanticsNodes().size

    /** Where the line being read lies once all has settled. */
    private fun readingPlace(text: String): Float {
        repeat(40) { stage.frame(16) }
        return top(text)
    }

    @Test
    fun everyLineIsReadAtOnePlaceAndNothingMovesBetween() {
        stage.lines = song("甲")
        stage.open("soft-band", 1_600)
        val place = readingPlace("甲0 句")
        for (i in 1..4) {
            stage.play(1_000)
            stage.play(1_000)
            assertEquals("line $i", place, top("甲$i 句"), 1.5f)
        }
        // In the middle of a word only its ink changes.
        val before = top("甲5 句")
        stage.play(300)
        assertEquals(before, top("甲5 句"), 0.01f)
    }

    @Test
    fun scrollingStopsFollowingUntilTheListenerIsDone() {
        for (style in listOf("line-wave", "pair", "focus")) {
            stage.lines = song(style)
            if (style == "line-wave") stage.open(style, 9_700) else {
                stage.prefs = stage.prefs.copy(motionStyle = style)
                stage.seek(9_700)
            }
            val place = readingPlace("${style}4 句")
            val list = compose.onNodeWithText("${style}4 句")
            list.performTouchInput {
                down(center)
                repeat(6) { moveBy(androidx.compose.ui.geometry.Offset(0f, -30f)); advanceEventTime(30) }
            }
            stage.frame(16)
            stage.frame(16)
            val held = top("${style}4 句")
            assertTrue("$style: $held of $place", held < place - 80)
            // Two lines later in the song it still is where the finger has it.
            stage.play(3_000)
            // A line given up shrinks a little about its middle.
            assertEquals(style, held, top("${style}4 句"), 6f)
            compose.onNodeWithText("${style}4 句").performTouchInput { advanceEventTime(400); up() }
            stage.play(3_000)
            assertTrue(style, abs(top("${style}5 句") - place) > 20)
            // 3.5 s after it let go, the list takes it up again, without a jump.
            var last = 0f
            var most = 0f
            var line = ""
            repeat(110) {
                stage.play(16)
                val now = "$style${((stage.reported - 1_000) / 2_000)} 句"
                val y = top(now)
                if (line == now) most = maxOf(most, abs(y - last))
                line = now
                last = y
            }
            assertEquals(style, place, readingPlace(line), 2f)
            assertTrue("$style went $most px in a frame", most < 90)
            stage.playing = false
        }
    }

    @Test
    fun linesArrivingOneByOneKeepClearOfEachOther() {
        val sub = "a translation long enough to run on into a second row under the line it belongs to"
        stage.lines = song("甲", 9).map { it.copy(translation = sub) }
        stage.open("line-wave", 6_900)
        // On to the next line, and back to the one before.
        for (back in listOf(false, true)) {
            stage.playing = false
            stage.seek(6_900)
            repeat(40) { stage.frame(16) }
            fun gaps() = listOf("甲1 句", "甲2 句", "甲3 句", "甲4 句").map(::top).zipWithNext { a, b -> b - a }
            val still = gaps()
            var most = 0f
            if (back) stage.seek(4_990)
            stage.playing = true
            repeat(40) {
                stage.frame(16)
                gaps().zip(still) { now, then -> most = maxOf(most, then - now) }
            }
            // They do come one by one, and stay well apart: 18 px lie between two of them.
            assertTrue("back=$back: closer by $most", most < 12 && (back || most > 4))
        }
    }

    @Test
    fun theTranslationIsNeverBrighterThanTheWordsSung() {
        // Solid letters, for the light of one to be read off a pixel.
        val sub = "█████"
        stage.lines = listOf(
            LyricLine(
                1_000, 9_000, "███ ███", translation = sub, timed = true,
                words = listOf(LyricWord("███ ", 1_000, 1_600), LyricWord("███", 6_000, 9_000)),
            ),
        )
        stage.open("soft-band", 5_000)
        for (style in LyricMotionStyle.entries - LyricMotionStyle.CLASSIC) {
            stage.prefs = stage.prefs.copy(motionStyle = style.id)
            repeat(20) { stage.frame(16) }
            val box = compose.onNodeWithText("███ ███").fetchSemanticsNode().boundsInRoot
            val shot = stage.picture()
            fun light(from: Float, to: Float) = (from.toInt() until to.toInt()).maxOf { y ->
                (4..24).maxOf { android.graphics.Color.green(shot.getPixel(box.left.toInt() + it, y)) }
            }
            // The row of the line is 35 high.
            val sung = light(box.top, box.top + 30)
            val under = light(box.top + 40, box.bottom)
            assertTrue("$style: sung $sung, translation $under", under in 90..sung)
        }
    }

    @Test
    fun jumpsEndAtTheReadingPlaceWithoutQueueing() {
        stage.lines = song("甲")
        stage.open("focus", 3_700)
        val place = readingPlace("甲1 句")
        stage.playing = true
        // Back and forth faster than any of them could end.
        for (to in longArrayOf(21_300, 5_300, 41_300, 7_300, 9_300)) {
            stage.seek(to)
            repeat(5) { stage.frame(16) }
        }
        repeat(16) { stage.frame(16) }
        assertEquals(place, top("甲4 句"), 2f)
        // Paused, too, and the frame it is paused on stays.
        stage.playing = false
        stage.seek(13_700)
        repeat(20) { stage.frame(16) }
        assertEquals(place, top("甲6 句"), 2f)
    }

    @Test
    fun aCancelledDragOfTheProgressLeavesTheLyricsAlone() {
        stage.lines = song("甲", 9)
        stage.open("lift", 5_300)
        val place = readingPlace("甲2 句")
        val bar = compose.onNodeWithContentDescription("播放进度")
        bar.performTouchInput { down(centerLeft); moveTo(center) }
        repeat(10) { stage.frame(16) }
        assertEquals(place, top("甲2 句"), 0.5f)
        bar.performTouchInput { cancel() }
        repeat(20) { stage.frame(16) }
        assertEquals(place, top("甲2 句"), 0.5f)
        assertTrue(stage.seeks.isEmpty())
        bar.performTouchInput { down(centerLeft); moveTo(centerLeft.copy(x = width * 0.5f)); up() }
        repeat(20) { stage.frame(16) }
        assertEquals(1, stage.seeks.size)
        assertEquals(place, top("甲${(stage.seeks.single() - 1_000) / 2_000} 句"), 2f)
    }

    @Test
    fun aNewSongOrVersionStartsClean() {
        stage.lines = song("甲")
        stage.open("line-wave", 21_300)
        val place = readingPlace("甲10 句")
        stage.play(200)
        compose.runOnIdle {
            stage.lines = song("乙")
            stage.song = "next"
            stage.seek(0)
        }
        stage.frame(16)
        stage.frame(16)
        assertEquals(0, (0..39).sumOf { shown("甲$it 句") })
        compose.onNodeWithText("乙0 句").assertIsDisplayed()
        // The same song in another version, in the middle of it.
        stage.seek(21_300)
        repeat(30) { stage.frame(16) }
        compose.runOnIdle { stage.lines = song("丙") }
        stage.frame(16)
        stage.frame(16)
        assertEquals(0, (0..39).sumOf { shown("乙$it 句") })
        assertEquals(place, top("丙10 句"), 2f)
    }

    @Test
    fun loopsKeepComingBackToTheSamePlace() {
        stage.lines = song("甲")
        stage.open("pair", 5_600)
        val place = readingPlace("甲2 句")
        repeat(4) {
            stage.play(2_500)
            stage.seek(5_600)
            repeat(20) { stage.frame(16) }
            assertEquals("round $it", place, top("甲2 句"), 2f)
        }
    }

    @Test
    fun offsetsBelowZeroDoNotLightTheFirstLineEarly() {
        stage.lines = listOf(LyricLine(0, 3_000, "开头", timed = true, words = listOf(LyricWord("开头", 0, 3_000))))
        stage.prefs = LyricsUserPrefs().adjustOffset("preview", -2_000)
        stage.open("soft-band", 0)
        val dark = brightness()
        stage.play(1_500)
        assertEquals(dark, brightness(), 0.5)
        stage.play(2_500)
        assertTrue(brightness() > dark + 1)
    }

    private fun brightness(): Double {
        val picture = stage.picture()
        val box = compose.onNodeWithText("开头").fetchSemanticsNode().boundsInRoot
        var sum = 0.0
        for (y in box.top.toInt() until box.bottom.toInt()) for (x in box.left.toInt() until box.left.toInt() + 60) {
            sum += android.graphics.Color.green(picture.getPixel(x, y))
        }
        return sum / (box.height * 60)
    }

    @Test
    fun tappingALineSeeksThereAndHiddenLinesDoNot() {
        stage.lines = song("甲")
        stage.open("pair", 5_600)
        readingPlace("甲2 句")
        compose.onNodeWithText("甲3 句").performClick()
        assertEquals(listOf(7_000L), stage.seeks)
        repeat(30) { stage.frame(16) }
        // Out of the two seats: a tap there is one on the empty page.
        compose.onNodeWithText("甲5 句").performTouchInput { click(center) }
        assertEquals(1, stage.seeks.size)
    }

    @Test
    fun lyricsWithoutTimesOrNoneAtAllShowAsBefore() {
        stage.lines = listOf(LyricLine(0, 0, "没有时间的词"), LyricLine(0, 0, "第二行"))
        stage.plain = true
        stage.open("focus", 1_000)
        compose.onNodeWithText("没有时间的词").assertIsDisplayed()
        compose.onNodeWithText("第二行").assertIsDisplayed()
        compose.runOnIdle { stage.lines = emptyList(); stage.plain = false }
        repeat(3) { stage.frame(16) }
        compose.onNodeWithText("纯音乐或暂无歌词").assertIsDisplayed()
        compose.onNodeWithText("搜索歌词").assertDoesNotExist()
        compose.onNodeWithText("导入本地歌词").assertDoesNotExist()
        // Only whole lines have times.
        compose.runOnIdle { stage.lines = song("甲").map { it.copy(timed = false) } }
        stage.play(500)
        compose.onNodeWithText("甲1 句").assertIsDisplayed()
    }

    @Test
    fun theOpenStageShowsTheLineSungWithItsTranslationAndOpensTheList() {
        stage.stage = PlayerStageStyle.SCENE
        for ((i, style) in listOf("soft-band", "lift", "afterglow", "line-wave", "focus", "pair").withIndex()) {
            if (i == 0) stage.open(style, 5_400) else stage.prefs = stage.prefs.copy(motionStyle = style)
            stage.seek(5_400)
            repeat(30) { stage.frame(16) }
            compose.onNodeWithText("Stay with me tonight").assertIsDisplayed()
            compose.onNodeWithText("今晚留下来陪我").assertIsDisplayed()
            assertEquals(style, 0, shown("晚风轻轻吹过窗台"))
            assertEquals(style, if (style == "pair") 1 else 0, shown("快快快跑过这条街"))
        }
        compose.onNodeWithText("Stay with me tonight").performClick()
        repeat(40) { stage.frame(16) }
        compose.onNodeWithText("晚风轻轻吹过窗台").assertExists()
    }
}
