package com.markio520.cloudymusic

import com.markio520.cloudymusic.ui.player.KaraokeTiming
import com.markio520.cloudymusic.ui.player.lyricGuideDistance
import com.markio520.cloudymusic.ui.player.lyricJumpTime
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test
import kotlin.math.abs

class LyricGuideTest {
    @Test
    fun guideUsesViewportPaddingAndFullHeightOfWrappedLines() {
        // Centre at 60 in both the standard list and the overscanned motion list.
        for ((start, end) in listOf(-190 to 310, -440 to 560)) {
            assertEquals(0, lyricGuideDistance(start, end, -110, 175))
            assertEquals(10, lyricGuideDistance(start, end, 70, 25))
            assertEquals(15, lyricGuideDistance(start, end, 15, 30))
        }
    }

    @Test
    fun guideShowsAndSeeksPlaybackTime() {
        assertEquals(0L, lyricJumpTime(500, 800))
        assertEquals(1200L, lyricJumpTime(1500, 300))
        assertEquals(1800L, lyricJumpTime(1500, -300))
    }

    @Test
    fun classicKeepsIntensityLevelsWithinSubtleRange() {
        val levels = listOf(0f, 0.2f, 0.5f, 1f).map(KaraokeTiming::classicIntensity)
        assertTrue(levels.zipWithNext().all { (a, b) -> a < b })
        val large = levels.last()
        assertTrue(KaraokeTiming.popStartScale(large) <= 1.12f)
        repeat(400) {
            assertTrue(KaraokeTiming.sizeFactor(1234, it, large) in 0.95f..1.08f)
            assertTrue(abs(KaraokeTiming.tiltDegrees(1234, it, large)) <= 1.41f)
        }
    }
}
