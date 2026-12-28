package com.markio520.cloudymusic.ui

import android.app.Application
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.*
import androidx.compose.runtime.*
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.test.assertIsDisplayed
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.markio520.cloudymusic.core.LyricLine
import com.markio520.cloudymusic.core.LyricWord
import com.markio520.cloudymusic.ui.player.SweptLine
import com.markio520.cloudymusic.ui.player.interpolateLyricPosition
import kotlinx.coroutines.runBlocking
import org.junit.Assert.assertEquals
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config

@RunWith(RobolectricTestRunner::class)
@Config(sdk = [35], application = Application::class, qualifiers = "zh-rCN-w320dp-h480dp-port-mdpi", fontScale = 1.3f)
class PolishMainSweepTest {
    private val screen = ComposeScreen()
    @get:Rule val rules = screen.rules

    @Test fun stalledClockStopsRequestingFramesAndRespectsTheLatestLimit() {
        fun checkFrames(lead: Long, speed: Float, expectedFrames: Int) {
            var calls = 0
            val clock = object : MonotonicFrameClock {
                override suspend fun <R> withFrameNanos(onFrame: (Long) -> R): R {
                    check(calls < 110) { "stalled clock still requesting frames" }
                    return onFrame(calls++ * 16_000_000L)
                }
            }
            val shown = mutableLongStateOf(1_000L + lead)
            runBlocking(clock) { interpolateLyricPosition(shown, 1_000L, speed) }
            assertEquals(1_400L, shown.longValue)
            assertEquals(expectedFrames, calls)
        }
        checkFrames(0, 1f, 26)
        checkFrames(149, 1f, 17)
        checkFrames(150, 1f, 26)
        checkFrames(0, 0.25f, 101)
        checkFrames(0, 4f, 8)
        checkFrames(0, Float.NaN, 26)
    }

    @Test fun overlappingWordsAndWrappedTextCanSeekBackAndRelayout() {
        val words = listOf(
            LyricWord("测试 ", 100L, 500L), LyricWord("", 0L, 10L),
            LyricWord("ABC ", 750L, 950L), LyricWord("אבג", 320L, 760L),
            LyricWord("  ", 960L, 960L), LyricWord("春夏秋冬", 950L, 1800L),
        )
        val text = words.joinToString("") { it.text }
        val line = LyricLine(0L, 1800L, text, timed = true, words = words)
        var narrow by mutableStateOf(false)
        val position = mutableLongStateOf(0L)
        screen.compose.setContent {
            Column(Modifier.fillMaxSize().background(Color(0xFF202431)).padding(24.dp)) {
                Box(Modifier.width(if (narrow) 148.dp else 264.dp)) {
                    SweptLine(
                        line, position, TextStyle(fontSize = if (narrow) 28.sp else 24.sp, lineHeight = 36.sp),
                        accent = Color(0xFF72DFD0),
                    )
                }
            }
        }
        for ((id, time) in listOf("start" to 0L, "mid" to 520L, "end" to 2000L, "back" to 520L, "narrow" to 1200L)) {
            screen.compose.runOnIdle { position.longValue = time; narrow = id == "narrow" }
            screen.shot("M-sweep-$id")
            screen.compose.onNodeWithText(text).assertIsDisplayed()
        }
    }
}
