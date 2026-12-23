package com.markio520.cloudymusic

import com.markio520.cloudymusic.ui.player.formatPlayerTime
import org.junit.Assert.assertEquals
import org.junit.Test

class PlayerTimeFormatTest {
    @Test
    fun playerTimeUsesMinutesWithoutLeadingZero() {
        assertEquals("0:00", formatPlayerTime(-5))
        assertEquals("0:09", formatPlayerTime(9_400))
        assertEquals("4:12", formatPlayerTime(252_000))
        assertEquals("1:02:03", formatPlayerTime(3_723_000))
    }
}
