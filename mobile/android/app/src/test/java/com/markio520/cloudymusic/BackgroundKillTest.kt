package com.markio520.cloudymusic

import android.app.ActivityManager.RunningAppProcessInfo
import android.app.ApplicationExitInfo
import com.markio520.cloudymusic.playback.killedWhilePlaying
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class BackgroundKillTest {
    @Test
    fun onlyASystemKillWhilePlayingCounts() {
        val playing = RunningAppProcessInfo.IMPORTANCE_FOREGROUND_SERVICE
        assertTrue(killedWhilePlaying(ApplicationExitInfo.REASON_LOW_MEMORY, playing))
        assertTrue(killedWhilePlaying(ApplicationExitInfo.REASON_SIGNALED, playing))
        assertFalse(killedWhilePlaying(ApplicationExitInfo.REASON_USER_REQUESTED, playing))
        assertFalse(killedWhilePlaying(ApplicationExitInfo.REASON_CRASH, playing))
        assertFalse(killedWhilePlaying(ApplicationExitInfo.REASON_LOW_MEMORY, RunningAppProcessInfo.IMPORTANCE_CACHED))
    }
}
