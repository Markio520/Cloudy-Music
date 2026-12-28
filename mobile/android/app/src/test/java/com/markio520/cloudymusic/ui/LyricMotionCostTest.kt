package com.markio520.cloudymusic.ui

import android.app.Application
import com.markio520.cloudymusic.model.LyricMotionStyle
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config

/**
 * What a frame of each style costs next to 经典 on the same page and lyrics. JVM figures: they compare the styles
 * with each other and say nothing of a phone's frame time.
 */
@RunWith(RobolectricTestRunner::class)
@Config(sdk = [35], application = Application::class, qualifiers = "zh-rCN-w360dp-h720dp-port-mdpi")
class LyricMotionCostTest {
    private val screen = ComposeScreen()
    @get:Rule val rules = screen.rules
    private val stage = LyricStage(screen)

    // Of the JVM the test runs on, not in the Android library it is compiled against.
    private val threads = Class.forName("java.lang.management.ManagementFactory").getMethod("getThreadMXBean").invoke(null)
    private val allocated = Class.forName("com.sun.management.ThreadMXBean")
        .getMethod("getThreadAllocatedBytes", Long::class.javaPrimitiveType)
    private fun bytesOf(thread: Long) = allocated.invoke(threads, thread) as Long

    /** Median KB allocated and µs taken over the frames played from [from] for [ms]. */
    private fun cost(from: Long, ms: Long): Pair<Double, Double> {
        stage.playing = false
        stage.seek(from)
        repeat(40) { stage.frame(16) }
        stage.playing = true
        repeat(4) { stage.frame(16) }
        val me = Thread.currentThread().id
        val bytes = ArrayList<Long>()
        val nanos = ArrayList<Long>()
        repeat((ms / 16).toInt()) {
            val b = bytesOf(me)
            val t = System.nanoTime()
            stage.frame(16)
            nanos += System.nanoTime() - t
            bytes += bytesOf(me) - b
        }
        return bytes.sorted()[bytes.size / 2] / 1024.0 to nanos.sorted()[nanos.size / 2] / 1000.0
    }

    @Test
    fun framesNextToClassic() {
        stage.open("classic")
        val found = HashMap<LyricMotionStyle, Pair<Double, Double>>()
        val rests = HashMap<LyricMotionStyle, Pair<Double, Double>>()
        for (round in 0..2) for (style in LyricMotionStyle.entries) {
            stage.prefs = stage.prefs.copy(motionStyle = style.id)
            found[style] = cost(9_000, 2_400)
            rests[style] = cost(4_440, 256)
        }
        for (style in LyricMotionStyle.entries) {
            println("COST ${style.id}: singing %.1f KB %.0f us, resting %.1f KB %.0f us".format(
                found[style]!!.first, found[style]!!.second, rests[style]!!.first, rests[style]!!.second))
        }
        for (style in LyricMotionStyle.entries.drop(1)) {
            assertTrue("$style ${found[style]} of ${found[LyricMotionStyle.CLASSIC]}", found[style]!!.first <= found[LyricMotionStyle.CLASSIC]!!.first * 1.5)
        }
    }
}
