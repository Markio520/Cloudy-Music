package com.markio520.cloudymusic

import com.markio520.cloudymusic.ui.components.RowBounds
import com.markio520.cloudymusic.ui.components.edgeScrollSpeed
import com.markio520.cloudymusic.ui.components.moved
import com.markio520.cloudymusic.ui.components.reorderTarget
import org.junit.Assert.assertEquals
import org.junit.Assert.assertSame
import org.junit.Test

class ReorderableListTest {
    private fun rows(vararg heights: Float): List<RowBounds> {
        var top = 0f
        return heights.mapIndexed { i, h -> RowBounds(i, top, top + h).also { top += h } }
    }

    @Test
    fun movedPutsTheRowAtItsNewPlace() {
        val list = listOf("a", "b", "c", "d")
        assertEquals(listOf("b", "c", "a", "d"), list.moved(0, 2))
        assertEquals(listOf("d", "a", "b", "c"), list.moved(3, 0))
        assertSame(list, list.moved(1, 1))
        assertSame(list, list.moved(1, 9))
    }

    @Test
    fun rowsSwapOnceTheirMiddleIsCrossed() {
        val rows = rows(50f, 50f, 50f, 50f)
        assertEquals(1, reorderTarget(1, 60f, 110f, rows))
        assertEquals(2, reorderTarget(1, 80f, 130f, rows))
        assertEquals("一次跨过多行", 3, reorderTarget(0, 130f, 180f, rows))
        assertEquals(0, reorderTarget(2, 20f, 70f, rows))
    }

    @Test
    fun aTallNeighbourDoesNotSwapBack() {
        // 50 高的行往下拖过 100 高的行的中线，换位后同一手指位置不能再换回来。
        assertEquals(1, reorderTarget(0, 51f, 101f, rows(50f, 100f)))
        assertEquals(1, reorderTarget(1, 51f, 101f, rows(100f, 50f)))
    }

    @Test
    fun scrollsOnlyNearTheEdgesAndFasterCloser() {
        fun speed(top: Float) = edgeScrollSpeed(top, top + 50f, 0f, 500f, 40f, 100f)
        assertEquals(0f, speed(200f), 0f)
        assertEquals(-50f, speed(20f), 0.01f)
        assertEquals(-100f, speed(-10f), 0.01f)
        assertEquals(50f, speed(430f), 0.01f)
        assertEquals(100f, speed(480f), 0.01f)
    }
}
