package com.markio520.cloudymusic.playback

import android.app.Notification
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.content.Context
import android.content.Intent
import android.graphics.drawable.Icon
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.distinctUntilChanged
import kotlinx.coroutines.flow.map

internal const val ACTION_EXTEND_SLEEP_TIMER = "com.markio520.cloudymusic.action.EXTEND_SLEEP_TIMER"
internal const val SLEEP_NOTICE_MS = 60_000L

internal fun SleepTimerState.endsSoon(): Boolean =
    active && mode == SleepTimerMode.DURATION && remainingMs in 1L..SLEEP_NOTICE_MS

/** One minute before the timer stops the music: a quiet notification with 「+10 分钟」. */
internal class SleepTimerNotice(private val context: Context) {
    private val manager = context.getSystemService(NotificationManager::class.java)

    suspend fun follow(timer: Flow<SleepTimerState>) {
        try {
            timer.map { it.endsSoon() }.distinctUntilChanged().collect { if (it) show() else manager.cancel(ID) }
        } finally {
            manager.cancel(ID)
        }
    }

    /** Without the notification permission the system drops it, the timer itself is not affected. */
    private fun show() {
        manager.createNotificationChannel(NotificationChannel(CHANNEL, "睡眠定时", NotificationManager.IMPORTANCE_LOW))
        val extend = PendingIntent.getService(
            context,
            ID,
            Intent(context, CloudyPlaybackService::class.java).setAction(ACTION_EXTEND_SLEEP_TIMER),
            PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE,
        )
        manager.notify(
            ID,
            Notification.Builder(context, CHANNEL)
                .setSmallIcon(androidx.media3.session.R.drawable.media_session_service_notification_ic_music_note)
                .setContentTitle("1 分钟后停止播放")
                .setTimeoutAfter(SLEEP_NOTICE_MS)
                .setOnlyAlertOnce(true)
                .addAction(Notification.Action.Builder(null as Icon?, "+${SleepTimerManager.EXTEND_MINUTES} 分钟", extend).build())
                .build(),
        )
    }

    private companion object {
        const val CHANNEL = "sleep_timer"
        const val ID = 1002
    }
}
