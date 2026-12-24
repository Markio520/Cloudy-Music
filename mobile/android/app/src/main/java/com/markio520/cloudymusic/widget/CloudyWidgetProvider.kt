package com.markio520.cloudymusic.widget

import android.app.PendingIntent
import android.appwidget.AppWidgetManager
import android.appwidget.AppWidgetProvider
import android.content.ComponentName
import android.content.Context
import android.content.Intent
import android.content.res.Configuration
import android.graphics.Bitmap
import android.graphics.Canvas
import android.graphics.Paint
import android.graphics.PorterDuff
import android.graphics.PorterDuffXfermode
import android.graphics.Rect
import android.graphics.RectF
import android.graphics.drawable.BitmapDrawable
import android.widget.RemoteViews
import androidx.annotation.LayoutRes
import coil.imageLoader
import coil.request.ImageRequest
import coil.request.SuccessResult
import com.markio520.cloudymusic.CloudyApp
import com.markio520.cloudymusic.MainActivity
import com.markio520.cloudymusic.R
import com.markio520.cloudymusic.model.TrackItem
import com.markio520.cloudymusic.playback.CloudyPlaybackService
import com.markio520.cloudymusic.playback.PlaybackUiState
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext

const val ACTION_WIDGET_PLAY_PAUSE = "com.markio520.cloudymusic.widget.ACTION_WIDGET_PLAY_PAUSE"
const val ACTION_WIDGET_NEXT = "com.markio520.cloudymusic.widget.ACTION_WIDGET_NEXT"
const val ACTION_WIDGET_PREV = "com.markio520.cloudymusic.widget.ACTION_WIDGET_PREV"
const val ACTION_WIDGET_TOGGLE_FAV = "com.markio520.cloudymusic.widget.ACTION_WIDGET_TOGGLE_FAV"
const val EXTRA_OPEN_NOW_PLAYING = "com.markio520.cloudymusic.EXTRA_OPEN_NOW_PLAYING"

/**
 * 桌面小组件统一基类：处理广播动作并安全转发至 [CloudyApp.playback] / [CloudyApp.repository]。
 */
abstract class BaseCloudyWidgetProvider : AppWidgetProvider() {

    override fun onUpdate(
        context: Context,
        appWidgetManager: AppWidgetManager,
        appWidgetIds: IntArray,
    ) {
        val app = context.applicationContext as? CloudyApp
        if (app == null) {
            CloudyWidgetUpdater.updateAllWidgets(context, PlaybackUiState(), isFavorite = false)
            return
        }
        val state = app.playback.state.value
        val trackKey = state.currentTrack?.identityKey
        val pending = goAsync()
        val appCtx = context.applicationContext
        val providerClass = this::class.java
        CloudyWidgetUpdater.scope.launch {
            try {
                val liked = if (!trackKey.isNullOrBlank()) {
                    runCatching { trackKey in app.repository.getFavoriteKeys() }.getOrDefault(false)
                } else {
                    false
                }
                CloudyWidgetUpdater.updateProviderWidgetsSuspend(appCtx, providerClass, state, isFavorite = liked)
            } finally {
                pending.finish()
            }
        }
    }

    override fun onReceive(context: Context, intent: Intent) {
        super.onReceive(context, intent)
        val action = intent.action ?: return
        if (action !in handledActions) return

        val app = context.applicationContext as? CloudyApp ?: return
        val appCtx = context.applicationContext
        when (action) {
            CloudyPlaybackService.ACTION_PLAYBACK_STATE_CHANGED -> {
                val trackId = intent.getStringExtra(CloudyPlaybackService.EXTRA_TRACK_ID).orEmpty()
                val title = intent.getStringExtra(CloudyPlaybackService.EXTRA_TITLE).orEmpty()
                val artist = intent.getStringExtra(CloudyPlaybackService.EXTRA_ARTIST).orEmpty()
                val album = intent.getStringExtra(CloudyPlaybackService.EXTRA_ALBUM).orEmpty()
                val coverUri = intent.getStringExtra(CloudyPlaybackService.EXTRA_COVER_URI).orEmpty()
                val isPlaying = intent.getBooleanExtra(CloudyPlaybackService.EXTRA_IS_PLAYING, false)
                val isFavorite = intent.getBooleanExtra(CloudyPlaybackService.EXTRA_IS_FAVORITE, false)
                val track = if (trackId.isNotBlank()) {
                    TrackItem(
                        identityKey = trackId,
                        title = title,
                        artist = artist,
                        album = album,
                        coverUri = coverUri,
                    )
                } else {
                    null
                }
                val state = PlaybackUiState(currentTrack = track, isPlaying = isPlaying)
                val providerClass = this::class.java
                val pending = goAsync()
                CloudyWidgetUpdater.scope.launch {
                    try {
                        CloudyWidgetUpdater.updateProviderWidgetsSuspend(
                            context = appCtx,
                            providerClass = providerClass,
                            state = state,
                            isFavorite = isFavorite,
                        )
                    } finally {
                        pending.finish()
                    }
                }
            }
            ACTION_WIDGET_PLAY_PAUSE -> {
                val pending = goAsync()
                CloudyWidgetUpdater.scope.launch {
                    try {
                        val ctrl = app.playback.awaitConnected()
                        val st = app.playback.state.value
                        if (ctrl != null && (st.currentTrack != null || st.queue.isNotEmpty())) {
                            withContext(Dispatchers.Main.immediate) {
                                app.playback.togglePlayPause()
                            }
                        } else {
                            // Queue is empty even after restoring persisted snapshot:
                            // refresh widget to empty state where Play binds directly to Activity PendingIntent.
                            CloudyWidgetUpdater.updateAllWidgetsSuspend(appCtx, PlaybackUiState(), isFavorite = false)
                        }
                    } finally {
                        pending.finish()
                    }
                }
            }
            ACTION_WIDGET_NEXT -> {
                val pending = goAsync()
                CloudyWidgetUpdater.scope.launch {
                    try {
                        val ctrl = app.playback.awaitConnected()
                        if (ctrl != null) {
                            withContext(Dispatchers.Main.immediate) {
                                app.playback.skipToNext()
                            }
                        }
                    } finally {
                        pending.finish()
                    }
                }
            }
            ACTION_WIDGET_PREV -> {
                val pending = goAsync()
                CloudyWidgetUpdater.scope.launch {
                    try {
                        val ctrl = app.playback.awaitConnected()
                        if (ctrl != null) {
                            withContext(Dispatchers.Main.immediate) {
                                app.playback.skipToPrevious()
                            }
                        }
                    } finally {
                        pending.finish()
                    }
                }
            }
            ACTION_WIDGET_TOGGLE_FAV -> {
                val pending = goAsync()
                CloudyWidgetUpdater.scope.launch {
                    try {
                        app.playback.awaitRestored()
                        val track = app.playback.state.value.currentTrack ?: return@launch
                        val liked = app.repository.toggleFavorite(track)
                        withContext(Dispatchers.Main.immediate) {
                            app.playback.notifyFavoriteChanged(track.identityKey, liked)
                        }
                        CloudyWidgetUpdater.updateAllWidgetsSuspend(
                            context = appCtx,
                            state = app.playback.state.value,
                            isFavorite = liked,
                        )
                    } finally {
                        pending.finish()
                    }
                }
            }
        }
    }

    companion object {
        private val handledActions = setOf(
            ACTION_WIDGET_PLAY_PAUSE,
            ACTION_WIDGET_NEXT,
            ACTION_WIDGET_PREV,
            ACTION_WIDGET_TOGGLE_FAV,
            CloudyPlaybackService.ACTION_PLAYBACK_STATE_CHANGED,
        )
    }
}

/** 2×1 快捷播放小组件 */
class SmallCloudyWidgetProvider : BaseCloudyWidgetProvider()

/** 4×1 封面与播控小组件 */
class MediumCloudyWidgetProvider : BaseCloudyWidgetProvider()

/** 4×2 完整歌曲信息、播控与收藏小组件 */
class LargeCloudyWidgetProvider : BaseCloudyWidgetProvider()

/**
 * 桌面小组件统一渲染与异步封面更新器。
 * - 自动适配系统深浅色模式（DayNight）
 * - 异步缩放加载封面 Bitmap（最大 192×192，避免 TransactionTooLargeException）
 * - 无封面或无播放曲目时展示默认 Cloudy 品牌图标与优雅空状态
 */
object CloudyWidgetUpdater {

    const val ACTION_PLAY_PAUSE = ACTION_WIDGET_PLAY_PAUSE
    const val ACTION_NEXT = ACTION_WIDGET_NEXT
    const val ACTION_PREV = ACTION_WIDGET_PREV
    const val ACTION_TOGGLE_FAV = ACTION_WIDGET_TOGGLE_FAV

    private const val MAX_COVER_PX = 192
    private const val COVER_RADIUS_PX = 24f

    internal val scope = CoroutineScope(SupervisorJob() + Dispatchers.IO)

    private data class WidgetSpec(
        val providerClass: Class<out AppWidgetProvider>,
        @LayoutRes val layoutRes: Int,
        val hasPrevNext: Boolean,
        val hasFavoriteAndAlbum: Boolean,
    )

    private val specs = listOf(
        WidgetSpec(
            providerClass = SmallCloudyWidgetProvider::class.java,
            layoutRes = R.layout.widget_cloudy_small,
            hasPrevNext = false,
            hasFavoriteAndAlbum = false,
        ),
        WidgetSpec(
            providerClass = MediumCloudyWidgetProvider::class.java,
            layoutRes = R.layout.widget_cloudy_medium,
            hasPrevNext = true,
            hasFavoriteAndAlbum = false,
        ),
        WidgetSpec(
            providerClass = LargeCloudyWidgetProvider::class.java,
            layoutRes = R.layout.widget_cloudy_large,
            hasPrevNext = true,
            hasFavoriteAndAlbum = true,
        ),
    )

    internal fun updateProgress(context: Context, state: PlaybackUiState) {
        val manager = AppWidgetManager.getInstance(context)
        for ((spec, ids) in activeSpecsFor(context, manager, null)) {
            val views = RemoteViews(context.packageName, spec.layoutRes)
            views.setProgressBar(R.id.widget_progress, 1000, widgetProgress(state), false)
            manager.partiallyUpdateAppWidget(ids, views)
        }
    }

    private fun widgetProgress(state: PlaybackUiState): Int {
        if (state.durationMs <= 0L) return 0
        return (state.positionMs.coerceIn(0L, state.durationMs).toDouble() / state.durationMs * 1000).toInt()
    }

    internal fun refreshWithFavoriteCheck(
        context: Context,
        app: CloudyApp,
        state: PlaybackUiState,
        trackKey: String?,
    ) {
        val appCtx = context.applicationContext
        scope.launch {
            val liked = if (!trackKey.isNullOrBlank()) {
                runCatching { trackKey in app.repository.getFavoriteKeys() }.getOrDefault(false)
            } else {
                false
            }
            updateAllWidgets(appCtx, state, isFavorite = liked)
        }
    }

    /**
     * 更新全部已添加到桌面的 Cloudy 小组件（小 / 中 / 大）。
     */
    fun updateAllWidgets(
        context: Context,
        state: PlaybackUiState,
        isFavorite: Boolean = false,
    ) {
        val appCtx = context.applicationContext
        val manager = AppWidgetManager.getInstance(appCtx) ?: return
        val activeSpecs = activeSpecsFor(appCtx, manager, providerFilter = null)
        if (activeSpecs.isEmpty()) return

        pushWidgetViews(appCtx, manager, activeSpecs, state, isFavorite, coverBitmap = null)

        val coverUri = state.currentTrack?.coverUri?.trim().orEmpty()
        if (coverUri.isNotBlank()) {
            scope.launch {
                val bitmap = loadScaledRoundedBitmap(appCtx, coverUri) ?: return@launch
                withContext(Dispatchers.Main.immediate) {
                    pushWidgetViews(appCtx, manager, activeSpecs, state, isFavorite, coverBitmap = bitmap)
                }
            }
        }
    }

    internal suspend fun updateAllWidgetsSuspend(
        context: Context,
        state: PlaybackUiState,
        isFavorite: Boolean = false,
    ) {
        updateSpecsSuspend(context, providerFilter = null, state = state, isFavorite = isFavorite)
    }

    internal suspend fun updateProviderWidgetsSuspend(
        context: Context,
        providerClass: Class<out AppWidgetProvider>,
        state: PlaybackUiState,
        isFavorite: Boolean = false,
    ) {
        updateSpecsSuspend(context, providerFilter = providerClass, state = state, isFavorite = isFavorite)
    }

    private suspend fun updateSpecsSuspend(
        context: Context,
        providerFilter: Class<out AppWidgetProvider>?,
        state: PlaybackUiState,
        isFavorite: Boolean,
    ) {
        val appCtx = context.applicationContext
        val manager = AppWidgetManager.getInstance(appCtx) ?: return
        val activeSpecs = activeSpecsFor(appCtx, manager, providerFilter)
        if (activeSpecs.isEmpty()) return

        withContext(Dispatchers.Main.immediate) {
            pushWidgetViews(appCtx, manager, activeSpecs, state, isFavorite, coverBitmap = null)
        }

        val coverUri = state.currentTrack?.coverUri?.trim().orEmpty()
        if (coverUri.isNotBlank()) {
            val bitmap = loadScaledRoundedBitmap(appCtx, coverUri) ?: return
            withContext(Dispatchers.Main.immediate) {
                pushWidgetViews(appCtx, manager, activeSpecs, state, isFavorite, coverBitmap = bitmap)
            }
        }
    }

    private fun activeSpecsFor(
        context: Context,
        manager: AppWidgetManager,
        providerFilter: Class<out AppWidgetProvider>?,
    ): List<Pair<WidgetSpec, IntArray>> =
        specs.mapNotNull { spec ->
            if (providerFilter != null && spec.providerClass != providerFilter) return@mapNotNull null
            val ids = manager.getAppWidgetIds(ComponentName(context, spec.providerClass))
            if (ids.isEmpty()) null else spec to ids
        }

    private fun pushWidgetViews(
        context: Context,
        manager: AppWidgetManager,
        activeSpecs: List<Pair<WidgetSpec, IntArray>>,
        state: PlaybackUiState,
        isFavorite: Boolean,
        coverBitmap: Bitmap?,
    ) {
        val track = state.currentTrack
        val isPlaying = state.isPlaying
        for ((spec, ids) in activeSpecs) {
            val views = buildRemoteViews(
                context = context,
                spec = spec,
                track = track,
                isPlaying = isPlaying,
                isFavorite = isFavorite,
                coverBitmap = coverBitmap,
            )
            val snapshot = (context.applicationContext as? CloudyApp)?.playback?.state?.value
            if (snapshot?.currentTrack?.identityKey == track?.identityKey && snapshot != null) {
                views.setProgressBar(R.id.widget_progress, 1000, widgetProgress(snapshot), false)
            }
            manager.updateAppWidget(ids, views)
        }
    }

    private fun buildRemoteViews(
        context: Context,
        spec: WidgetSpec,
        track: TrackItem?,
        isPlaying: Boolean,
        isFavorite: Boolean,
        coverBitmap: Bitmap?,
    ): RemoteViews {
        val views = RemoteViews(context.packageName, spec.layoutRes)
        val isDark = isNightMode(context)

        // DayNight 语义配色（沿用 Cloudy 深浅色基调与经典红 #E14249）
        val bgTint = if (isDark) 0xEB1C1C22.toInt() else 0xF5FFFFFF.toInt()
        val inkPrimary = if (isDark) 0xFFF5F5F7.toInt() else 0xFF1D1D1F.toInt()
        val inkSecondary = if (isDark) 0xA3EBEBF5.toInt() else 0x993C3C43.toInt()
        val accentRed = if (isDark) 0xFFF0585B.toInt() else 0xFFE14249.toInt()

        views.setInt(R.id.widget_bg_surface, "setColorFilter", bgTint)
        views.setTextColor(R.id.widget_title, inkPrimary)
        views.setTextColor(R.id.widget_subtitle, inkSecondary)

        val title = track?.title?.ifBlank { "未知曲目" } ?: "Cloudy"
        val subtitle = when {
            track == null -> if (spec.hasPrevNext) "轻触打开播放器" else "轻触打开"
            track.artist.isNotBlank() -> track.artist
            else -> "未知艺术家"
        }
        views.setTextViewText(R.id.widget_title, title)
        views.setTextViewText(R.id.widget_subtitle, subtitle)

        // 封面或默认 Cloudy 图标
        if (coverBitmap != null) {
            views.setImageViewBitmap(R.id.widget_cover, coverBitmap)
        } else {
            val brandIcon = if (isDark) R.drawable.ic_cloudy_brand_dark else R.drawable.ic_cloudy_brand_light
            views.setImageViewResource(R.id.widget_cover, brandIcon)
        }

        // 播放 / 暂停按钮（无曲目时直接绑定 Activity PendingIntent，规避 Android 10+ 后台 Receiver BAL 拦截）
        views.setImageViewResource(
            R.id.widget_btn_play_pause,
            if (isPlaying) android.R.drawable.ic_media_pause else android.R.drawable.ic_media_play,
        )
        views.setOnClickPendingIntent(
            R.id.widget_btn_play_pause,
            if (track == null) {
                openPlayerPendingIntent(context)
            } else {
                actionPendingIntent(context, spec.providerClass, ACTION_WIDGET_PLAY_PAUSE, 101)
            },
        )

        // 上一首 / 下一首
        if (spec.hasPrevNext) {
            views.setInt(R.id.widget_btn_prev, "setColorFilter", inkPrimary)
            views.setInt(R.id.widget_btn_next, "setColorFilter", inkPrimary)
            views.setOnClickPendingIntent(
                R.id.widget_btn_prev,
                actionPendingIntent(context, spec.providerClass, ACTION_WIDGET_PREV, 102),
            )
            views.setOnClickPendingIntent(
                R.id.widget_btn_next,
                actionPendingIntent(context, spec.providerClass, ACTION_WIDGET_NEXT, 103),
            )
        }

        // 大尺寸：专辑 / 品牌标签与红心收藏
        if (spec.hasFavoriteAndAlbum) {
            val albumLabel = track?.album?.ifBlank { "Cloudy" } ?: "Cloudy"
            views.setTextViewText(R.id.widget_album, albumLabel)
            views.setTextColor(R.id.widget_album, accentRed)

            views.setTextViewText(R.id.widget_btn_fav, if (isFavorite && track != null) "♥" else "♡")
            views.setTextColor(R.id.widget_btn_fav, if (isFavorite && track != null) accentRed else inkSecondary)
            views.setOnClickPendingIntent(
                R.id.widget_btn_fav,
                actionPendingIntent(context, spec.providerClass, ACTION_WIDGET_TOGGLE_FAV, 104),
            )
        }

        // 点击小组件主体进入播放页
        views.setOnClickPendingIntent(R.id.widget_root, openPlayerPendingIntent(context))
        return views
    }

    private fun isNightMode(context: Context): Boolean {
        val mode = context.resources.configuration.uiMode and Configuration.UI_MODE_NIGHT_MASK
        return mode == Configuration.UI_MODE_NIGHT_YES
    }

    private fun openPlayerPendingIntent(context: Context): PendingIntent {
        val intent = Intent(context, MainActivity::class.java).apply {
            flags = Intent.FLAG_ACTIVITY_NEW_TASK or Intent.FLAG_ACTIVITY_SINGLE_TOP
            putExtra(EXTRA_OPEN_NOW_PLAYING, true)
        }
        return PendingIntent.getActivity(
            context,
            200,
            intent,
            PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE,
        )
    }

    private fun actionPendingIntent(
        context: Context,
        providerClass: Class<out AppWidgetProvider>,
        action: String,
        requestCode: Int,
    ): PendingIntent {
        val intent = Intent(context, providerClass).apply {
            this.action = action
        }
        return PendingIntent.getBroadcast(
            context,
            requestCode + providerClass.name.hashCode() and 0x7FFF,
            intent,
            PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE,
        )
    }

    private suspend fun loadScaledRoundedBitmap(context: Context, uri: String): Bitmap? =
        runCatching {
            val request = ImageRequest.Builder(context)
                .data(uri)
                .size(MAX_COVER_PX, MAX_COVER_PX)
                .allowHardware(false)
                .build()
            val result = context.imageLoader.execute(request) as? SuccessResult ?: return null
            val raw = (result.drawable as? BitmapDrawable)?.bitmap ?: return null
            val scaled = if (raw.width > MAX_COVER_PX || raw.height > MAX_COVER_PX) {
                Bitmap.createScaledBitmap(raw, MAX_COVER_PX, MAX_COVER_PX, true)
            } else {
                raw
            }
            roundCorners(scaled, COVER_RADIUS_PX)
        }.getOrNull()

    private fun roundCorners(source: Bitmap, radiusPx: Float): Bitmap {
        val size = minOf(source.width, source.height).coerceIn(1, MAX_COVER_PX)
        val output = Bitmap.createBitmap(size, size, Bitmap.Config.ARGB_8888)
        val canvas = Canvas(output)
        val paint = Paint(Paint.ANTI_ALIAS_FLAG)
        val rect = Rect(0, 0, size, size)
        val rectF = RectF(rect)
        canvas.drawRoundRect(rectF, radiusPx, radiusPx, paint)
        paint.xfermode = PorterDuffXfermode(PorterDuff.Mode.SRC_IN)
        val left = (source.width - size) / 2
        val top = (source.height - size) / 2
        val srcRect = Rect(left, top, left + size, top + size)
        canvas.drawBitmap(source, srcRect, rect, paint)
        return output
    }
}
