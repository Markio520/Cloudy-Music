package com.markio520.cloudymusic.playback

import android.app.ActivityManager
import android.app.ActivityManager.RunningAppProcessInfo
import android.app.ApplicationExitInfo
import android.content.Context
import android.os.Build

/**
 * The system, not the user, ended the app while it was playing in the background: it ran as a foreground
 * service. Swiping the app away is [ApplicationExitInfo.REASON_USER_REQUESTED] and does not count.
 */
@androidx.annotation.RequiresApi(Build.VERSION_CODES.R)
internal fun killedWhilePlaying(reason: Int, importance: Int): Boolean =
    importance == RunningAppProcessInfo.IMPORTANCE_FOREGROUND_SERVICE && reason in setOf(
        ApplicationExitInfo.REASON_LOW_MEMORY,
        ApplicationExitInfo.REASON_EXCESSIVE_RESOURCE_USAGE,
        ApplicationExitInfo.REASON_SIGNALED,
        ApplicationExitInfo.REASON_OTHER,
    )

/** Android 10 and older do not record why a process ended. */
internal fun wasKilledWhilePlaying(context: Context): Boolean =
    Build.VERSION.SDK_INT >= Build.VERSION_CODES.R && runCatching {
        context.getSystemService(ActivityManager::class.java)
            .getHistoricalProcessExitReasons(context.packageName, 0, 16)
            .any { killedWhilePlaying(it.reason, it.importance) }
    }.getOrDefault(false)
