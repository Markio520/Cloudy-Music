package com.markio520.cloudymusic

import com.markio520.cloudymusic.model.TrackItem
import com.markio520.cloudymusic.ui.components.sliderFraction
import com.markio520.cloudymusic.ui.components.sliderValueAt
import com.markio520.cloudymusic.ui.player.queueInitialIndex
import com.markio520.cloudymusic.ui.player.queueRowKeys
import com.markio520.cloudymusic.ui.player.shouldRemoveOnSwipe
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class SliderAndQueueSheetTest {
    private fun track(key: String) = TrackItem(identityKey = key, title = key, artist = "a", uri = "file:///$key")

    @Test
    fun sliderMapsFingerToValueBetweenKnobCentres() {
        assertEquals(0f, sliderValueAt(0f, 218f, 9f, 0f..100f), 0.001f)
        assertEquals(0f, sliderValueAt(9f, 218f, 9f, 0f..100f), 0.001f)
        assertEquals(50f, sliderValueAt(109f, 218f, 9f, 0f..100f), 0.001f)
        assertEquals(100f, sliderValueAt(500f, 218f, 9f, 0f..100f), 0.001f)
        assertEquals(0f, sliderValueAt(109f, 218f, 9f, -12f..12f), 0.001f)
    }

    @Test
    fun sliderSnapsToSteps() {
        // 交叉渐变：0..12 秒，11 个中间档 = 每秒一档
        val v = sliderValueAt(9f + 200f * 0.27f, 218f, 9f, 0f..12f, steps = 11)
        assertEquals(3f, v, 0.001f)
    }

    @Test
    fun sliderFractionClampsAndSurvivesEmptyRange() {
        assertEquals(0f, sliderFraction(-5f, 0f..10f), 0f)
        assertEquals(1f, sliderFraction(50f, 0f..10f), 0f)
        assertEquals(0f, sliderFraction(3f, 3f..3f), 0f)
    }

    @Test
    fun queueOpensAtTheSongBeforeCurrent() {
        assertEquals(0, queueInitialIndex(-1))
        assertEquals(0, queueInitialIndex(0))
        assertEquals(6, queueInitialIndex(7))
    }

    @Test
    fun rowKeysStayWithTheirSongAndSeparateRepeats() {
        val queue = listOf(track("x"), track("y"), track("x"), track("z"))
        val keys = queueRowKeys(queue)
        assertEquals(keys.size, keys.toSet().size)
        assertEquals(listOf("y#0", "x#0", "z#0"), queueRowKeys(queue.drop(1)))
        assertEquals(keys[3], queueRowKeys(queue.drop(1)).last())
    }

    @Test
    fun swipeRemovesOnlyLeftwardPastThresholdOrFlick() {
        assertTrue(shouldRemoveOnSwipe(-450f, 1000f, 0f, 2000f))
        assertFalse(shouldRemoveOnSwipe(-300f, 1000f, 0f, 2000f))
        assertTrue(shouldRemoveOnSwipe(-200f, 1000f, -2500f, 2000f))
        assertFalse(shouldRemoveOnSwipe(-20f, 1000f, -2500f, 2000f))
        assertFalse(shouldRemoveOnSwipe(-600f, 1000f, 2500f, 2000f))
        assertFalse(shouldRemoveOnSwipe(0f, 1000f, -2500f, 2000f))
    }
}
