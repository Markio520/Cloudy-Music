package com.markio520.cloudymusic.data.download

import android.app.Notification
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.app.Service
import android.app.job.JobInfo
import android.app.job.JobParameters
import android.app.job.JobScheduler
import android.app.job.JobService
import android.content.BroadcastReceiver
import android.content.ComponentName
import android.content.Context
import android.content.Intent
import android.content.pm.ServiceInfo
import android.net.NetworkCapabilities
import android.net.NetworkRequest
import android.os.Build
import android.os.IBinder
import androidx.annotation.RequiresApi
import androidx.core.app.NotificationCompat
import com.markio520.cloudymusic.CloudyApp
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.cancel
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.combine
import kotlinx.coroutines.flow.conflate
import kotlinx.coroutines.flow.distinctUntilChanged
import kotlinx.coroutines.flow.takeWhile
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.launch

/** What is left to download, for the notification and for keeping the app alive meanwhile. */
internal data class DownloadWork(
    val remaining: Int,
    /** Title of the song being received, empty while everything waits. */
    val title: String,
    /** 0–100, or -1 when the size is unknown. */
    val percent: Int,
)

/** Null when nothing is left. Paused and failed downloads wait for the user, not for time or network. */
internal fun downloadWork(tasks: List<DownloadTask>): DownloadWork? {
    val left = tasks.filter { it.status == DownloadStatus.DOWNLOADING || it.status == DownloadStatus.QUEUED }
    if (left.isEmpty()) return null
    val running = left.filter { it.status == DownloadStatus.DOWNLOADING }
    val total = running.sumOf { it.totalBytes }
    val known = running.isNotEmpty() && running.all { it.totalBytes > 0L }
    return DownloadWork(
        remaining = left.size,
        title = running.firstOrNull()?.title.orEmpty(),
        percent = if (known) (running.sumOf { it.downloadedBytes } * 100 / total).toInt().coerceIn(0, 100) else -1,
    )
}

internal enum class BackgroundMode { NONE, JOB, SERVICE }

/**
 * From Android 14 on the system runs a user-initiated job and waits for the network itself. Before
 * that a foreground service runs only while something can be received: it must not sit there for
 * hours until Wi-Fi comes back.
 */
internal fun backgroundMode(sdk: Int, work: DownloadWork?, networkUsable: Boolean): BackgroundMode = when {
    work == null -> BackgroundMode.NONE
    sdk >= 34 -> BackgroundMode.JOB
    networkUsable || work.title.isNotEmpty() -> BackgroundMode.SERVICE
    else -> BackgroundMode.NONE
}

/** Starts and ends the job or service that lets downloads continue while the app is not on screen. */
class DownloadBackground internal constructor(private val context: Context, private val downloads: DownloadManager) {
    private val retry = MutableStateFlow(0)

    @Volatile
    private var refused = false

    internal fun attach(scope: CoroutineScope) {
        scope.launch {
            downloads.awaitRestored()
            combine(downloads.tasks, downloads.networkUsable, downloads.meteredAllowed, retry) { tasks, usable, metered, attempt ->
                Triple(backgroundMode(Build.VERSION.SDK_INT, downloadWork(tasks), usable), metered, attempt)
            }.distinctUntilChanged().collect { (mode, metered, _) ->
                refused = runCatching { apply(mode, metered) }.isFailure
            }
        }
    }

    /** The system refuses a start from the background, so it is made up for when the app is on screen. */
    fun onAppVisible() {
        if (refused) retry.value++
    }

    private fun apply(mode: BackgroundMode, metered: Boolean) {
        when (mode) {
            BackgroundMode.JOB -> if (Build.VERSION.SDK_INT >= 34) scheduleJob(metered)
            BackgroundMode.SERVICE -> context.startForegroundService(Intent(context, DownloadService::class.java))
            // The service and a running job end by themselves; this removes a job that still waits.
            BackgroundMode.NONE -> if (Build.VERSION.SDK_INT >= 34) {
                context.getSystemService(JobScheduler::class.java).cancel(JOB_ID)
            }
        }
    }

    @RequiresApi(34)
    private fun scheduleJob(metered: Boolean) {
        val network = NetworkRequest.Builder().addCapability(NetworkCapabilities.NET_CAPABILITY_INTERNET)
        if (!metered) network.addCapability(NetworkCapabilities.NET_CAPABILITY_NOT_METERED)
        val job = JobInfo.Builder(JOB_ID, ComponentName(context, DownloadJobService::class.java))
            .setUserInitiated(true)
            .setRequiredNetwork(network.build())
            .build()
        check(context.getSystemService(JobScheduler::class.java).schedule(job) == JobScheduler.RESULT_SUCCESS)
    }

    companion object {
        internal const val JOB_ID = 41
        internal const val NOTIFICATION_ID = 41
    }
}

class DownloadJobService : JobService() {
    private val scope = CoroutineScope(SupervisorJob() + Dispatchers.Main.immediate)
    private var updates: Job? = null

    override fun onStartJob(params: JobParameters): Boolean {
        // JobService itself exists on all supported versions. User-initiated
        // transfer notifications are only available from Android 14.
        if (Build.VERSION.SDK_INT < 34) return false
        updates?.cancel()
        val downloads = (application as CloudyApp).downloadManager
        setNotification(params, DownloadBackground.NOTIFICATION_ID,
            downloadNotification(this, downloadWork(downloads.tasks.value)), JOB_END_NOTIFICATION_POLICY_REMOVE)
        updates = scope.launch {
            downloads.whileWorking { work ->
                setNotification(params, DownloadBackground.NOTIFICATION_ID, downloadNotification(this@DownloadJobService, work),
                    JOB_END_NOTIFICATION_POLICY_REMOVE)
            }
            jobFinished(params, false)
        }
        return true
    }

    override fun onStopJob(params: JobParameters): Boolean {
        updates?.cancel()
        if (Build.VERSION.SDK_INT < 34) return false
        if (params.stopReason != JobParameters.STOP_REASON_USER) return true
        (application as CloudyApp).downloadManager.pauseAllActive()
        return false
    }

    override fun onDestroy() {
        scope.cancel()
        super.onDestroy()
    }
}

class DownloadService : Service() {
    private val scope = CoroutineScope(SupervisorJob() + Dispatchers.Main.immediate)
    private var updates: Job? = null

    override fun onBind(intent: Intent?): IBinder? = null

    override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int {
        val downloads = (application as CloudyApp).downloadManager
        show(downloadWork(downloads.tasks.value))
        updates?.cancel()
        updates = scope.launch {
            downloads.whileWorking(::show)
            stopForeground(STOP_FOREGROUND_REMOVE)
            stopSelf(startId)
        }
        return START_NOT_STICKY
    }

    private fun show(work: DownloadWork?) {
        val notification = downloadNotification(this, work)
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) {
            startForeground(DownloadBackground.NOTIFICATION_ID, notification, ServiceInfo.FOREGROUND_SERVICE_TYPE_DATA_SYNC)
        } else {
            startForeground(DownloadBackground.NOTIFICATION_ID, notification)
        }
    }

    override fun onDestroy() {
        scope.cancel()
        super.onDestroy()
    }
}

/** 全部暂停 / 全部取消 in the notification. */
class DownloadActionReceiver : BroadcastReceiver() {
    override fun onReceive(context: Context, intent: Intent) {
        val downloads = (context.applicationContext as CloudyApp).downloadManager
        when (intent.action) {
            ACTION_PAUSE -> downloads.pauseAllActive()
            ACTION_CANCEL -> downloads.cancelAllActive()
        }
    }

    companion object {
        const val ACTION_PAUSE = "com.markio520.cloudymusic.action.PAUSE_DOWNLOADS"
        const val ACTION_CANCEL = "com.markio520.cloudymusic.action.CANCEL_DOWNLOADS"
    }
}

/** Returns once nothing is left to do in the background. */
private suspend fun DownloadManager.whileWorking(show: (DownloadWork) -> Unit) {
    awaitRestored()
    combine(tasks, networkUsable) { list, usable ->
        downloadWork(list).takeIf { backgroundMode(Build.VERSION.SDK_INT, it, usable) != BackgroundMode.NONE }
    }.distinctUntilChanged().conflate().takeWhile { it != null }.collect { work ->
        show(checkNotNull(work))
        // The system drops notifications that change more often.
        delay(1_000)
    }
}

private const val CHANNEL_ID = "downloads"

private fun downloadNotification(context: Context, work: DownloadWork?): Notification {
    context.getSystemService(NotificationManager::class.java)
        .createNotificationChannel(NotificationChannel(CHANNEL_ID, "下载", NotificationManager.IMPORTANCE_LOW))
    fun action(name: String): PendingIntent = PendingIntent.getBroadcast(
        context, 0, Intent(context, DownloadActionReceiver::class.java).setAction(name), PendingIntent.FLAG_IMMUTABLE,
    )
    val open = context.packageManager.getLaunchIntentForPackage(context.packageName)
        ?.let { PendingIntent.getActivity(context, 0, it, PendingIntent.FLAG_IMMUTABLE) }
    return NotificationCompat.Builder(context, CHANNEL_ID)
        .setSmallIcon(android.R.drawable.stat_sys_download)
        .setContentTitle(if (work == null) "正在下载" else "正在下载 · 剩 ${work.remaining} 首")
        .setContentText(work?.title?.ifEmpty { "等待网络" })
        .setProgress(100, work?.percent?.coerceAtLeast(0) ?: 0, work == null || work.percent < 0)
        .setContentIntent(open)
        .setOnlyAlertOnce(true)
        .setOngoing(true)
        .setSilent(true)
        .setCategory(NotificationCompat.CATEGORY_PROGRESS)
        .setForegroundServiceBehavior(NotificationCompat.FOREGROUND_SERVICE_IMMEDIATE)
        .addAction(0, "全部暂停", action(DownloadActionReceiver.ACTION_PAUSE))
        .addAction(0, "全部取消", action(DownloadActionReceiver.ACTION_CANCEL))
        .build()
}
