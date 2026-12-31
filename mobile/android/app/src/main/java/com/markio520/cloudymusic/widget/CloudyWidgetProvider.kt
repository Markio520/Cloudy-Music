package com.markio520.cloudymusic.widget

import android.app.PendingIntent
import android.appwidget.AppWidgetManager
import android.appwidget.AppWidgetProvider
import android.content.ComponentName
import android.content.Context
import android.content.Intent
import android.graphics.Bitmap
import android.graphics.BitmapFactory
import android.graphics.Canvas
import android.graphics.Paint
import android.graphics.PorterDuff
import android.graphics.PorterDuffXfermode
import android.graphics.Rect
import android.graphics.RectF
import android.graphics.drawable.BitmapDrawable
import android.util.AtomicFile
import android.content.res.ColorStateList
import android.os.Build
import android.os.Bundle
import android.view.View
import android.widget.RemoteViews
import androidx.annotation.LayoutRes
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.toArgb
import coil.imageLoader
import coil.request.ImageRequest
import coil.request.SuccessResult
import com.markio520.cloudymusic.CloudyApp
import com.markio520.cloudymusic.MainActivity
import com.markio520.cloudymusic.R
import com.markio520.cloudymusic.model.AccentPreset
import com.markio520.cloudymusic.playback.PlaybackUiState
import com.markio520.cloudymusic.ui.theme.CoverPaletteExtractor
import com.markio520.cloudymusic.ui.theme.buildCloudyColors
import java.io.File
import kotlinx.coroutines.CancellationException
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
        val pending = goAsync()
        CloudyWidgetUpdater.scope.launch {
            try {
                CloudyWidgetUpdater.redraw(context.applicationContext)
            } finally {
                pending.finish()
            }
        }
    }

    /** A resized widget may have room for more, or less, than before. */
    override fun onAppWidgetOptionsChanged(
        context: Context,
        appWidgetManager: AppWidgetManager,
        appWidgetId: Int,
        newOptions: Bundle,
    ) = onUpdate(context, appWidgetManager, intArrayOf(appWidgetId))

    override fun onReceive(context: Context, intent: Intent) {
        super.onReceive(context, intent)
        val action = intent.action ?: return
        if (action !in handledActions) return

        val app = context.applicationContext as? CloudyApp ?: return
        when (action) {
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
                            CloudyWidgetUpdater.show(app, PlaybackUiState(), isFavorite = false)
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
                        CloudyWidgetUpdater.show(app, app.playback.state.value, isFavorite = liked)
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
    /** Narrower than this the 4×1 widget drops its cover so the title stays readable. */
    internal const val MEDIUM_COVER_MIN_DP = 300
    /** Shorter than this the 4×2 widget drops its top line so the buttons are not cut off. */
    internal const val LARGE_CAPTION_MIN_DP = 140

    internal val scope = CoroutineScope(SupervisorJob() + Dispatchers.IO)

    @Volatile private var updates: WidgetUpdates<Bitmap>? = null

    private fun updates(context: Context): WidgetUpdates<Bitmap> = updates ?: synchronized(this) {
        updates ?: create(context.applicationContext).also { updates = it }
    }

    private fun create(app: Context): WidgetUpdates<Bitmap> {
        val folder = File(app.filesDir, "widget")
        val stateFile = AtomicFile(File(folder, "state.json"))
        val coverFile = File(folder, "cover.webp")
        return WidgetUpdates(
            scope = scope,
            stored = {
                val state = runCatching { WidgetState.fromJson(stateFile.readFully().decodeToString()) }.getOrDefault(WidgetState())
                storedCoverUri = state.coverUri
                state.copy(playing = false) to BitmapFactory.decodeFile(coverFile.path)
            },
            store = { state ->
                // 换了封面，旧缩略图先删，重启后不会配错歌。
                if (state.coverUri != storedCoverUri) coverFile.delete()
                storedCoverUri = state.coverUri
                folder.mkdirs()
                runCatching {
                    val out = stateFile.startWrite()
                    out.write(state.toJson().toByteArray())
                    stateFile.finishWrite(out)
                }
            },
            load = { uri -> loadScaledRoundedBitmap(app, uri) },
            storeCover = { bitmap ->
                runCatching {
                    folder.mkdirs()
                    @Suppress("DEPRECATION") // 无损 WebP 的新常量要安卓 11
                    coverFile.outputStream().use { bitmap.compress(Bitmap.CompressFormat.WEBP, 90, it) }
                }
            },
            draw = { state, cover -> push(app, state, cover) },
        )
    }

    /** 盘上缩略图对应的封面地址，进程刚起来时未知。 */
    @Volatile private var storedCoverUri: String? = null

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

    /** 画出当前歌曲。封面还没取到时先画其余内容，取到后自己补上。 */
    internal suspend fun show(context: Context, state: PlaybackUiState, isFavorite: Boolean) {
        val track = state.currentTrack
        val live = (context.applicationContext as? CloudyApp)?.playback?.stateWithLiveProgress()
        val source = live?.takeIf { it.currentTrack?.identityKey == track?.identityKey } ?: state
        updates(context).update {
            if (track == null) WidgetState() else WidgetState(
                trackKey = track.identityKey,
                title = track.title,
                artist = track.artist,
                album = track.album,
                coverUri = track.coverUri.trim(),
                playing = state.isPlaying,
                favorite = isFavorite,
                progress = widgetProgress(state.positionMs, state.durationMs),
                lyric = widgetLyric(source, lyricOffsetMs),
            )
        }
    }

    internal fun refreshTheme(context: Context) {
        if (Build.VERSION.SDK_INT < Build.VERSION_CODES.S) return
        scope.launch {
            val manager = AppWidgetManager.getInstance(context) ?: return@launch
            if (activeSpecs(context, manager).isNotEmpty()) redraw(context)
        }
    }

    /** 系统要求重画。进程刚起来还没有恢复队列时，画上次留下的内容。 */
    internal suspend fun redraw(context: Context) {
        pushed = null // A new widget has nothing yet, so progress alone would not do.
        val live = (context.applicationContext as? CloudyApp)?.playback?.stateWithLiveProgress()
        updates(context).update { shown ->
            if (live?.currentTrack?.identityKey != shown.trackKey) shown
            else shown.copy(
                playing = live.isPlaying, progress = widgetProgress(live.positionMs, live.durationMs),
                lyric = widgetLyric(live, lyricOffsetMs),
            )
        }
    }

    /** 播放中每几秒一次，拖动进度时一次。 */
    internal fun updateProgress(context: Context, state: PlaybackUiState) {
        val key = state.currentTrack?.identityKey ?: return
        val manager = AppWidgetManager.getInstance(context) ?: return
        scope.launch {
            if (activeSpecs(context, manager).isEmpty()) {
                largeActive = false
                return@launch
            }
            updates(context).update(skipUnchanged = true) { shown ->
                if (shown.trackKey == key) shown.copy(
                    progress = widgetProgress(state.positionMs, state.durationMs),
                    lyric = widgetLyric(state, lyricOffsetMs),
                ) else shown
            }
        }
    }

    @Volatile private var largeActive = false
    @Volatile private var lyricOffsetMs = 0L
    private var lastLyricCheck = 0L

    /** Called on the existing playback ticker. No new timer, disk writes or per-frame binder calls. */
    internal fun updateLyric(context: Context, state: PlaybackUiState, now: Long) {
        if (!largeActive || now - lastLyricCheck < 900L) return
        lastLyricCheck = now
        val shown = pushed?.first ?: return
        if (shown.trackKey != state.currentTrack?.identityKey) return
        val lyric = widgetLyric(state, lyricOffsetMs)
        if (shown.lyric == lyric) return
        scope.launch {
            updates(context).update(skipUnchanged = true) {
                if (it.trackKey == shown.trackKey) it.copy(lyric = lyric) else it
            }
        }
    }

    internal fun widgetProgress(positionMs: Long, durationMs: Long): Int =
        if (durationMs <= 0L) 0 else (positionMs.coerceIn(0L, durationMs).toDouble() / durationMs * 1000).toInt()

    private fun activeSpecs(context: Context, manager: AppWidgetManager): List<Pair<WidgetSpec, IntArray>> =
        specs.mapNotNull { spec ->
            val ids = manager.getAppWidgetIds(ComponentName(context, spec.providerClass))
            if (ids.isEmpty()) null else spec to ids
        }

    @Volatile private var pushed: Pair<WidgetState, Boolean>? = null

    /** Android 12+ launchers choose the matching tint on day/night changes. */
    private fun progressColors(context: Context, cover: Bitmap?): Pair<Int, Int>? {
        val app = context.applicationContext as? CloudyApp ?: return null
        if (Build.VERSION.SDK_INT < Build.VERSION_CODES.S) return null
        val preset = app.repository.getAccentPreset()
        val custom = if (preset == AccentPreset.CUSTOM) Color(app.repository.getCustomAccent()) else null
        val palette = if (preset == AccentPreset.COVER) CoverPaletteExtractor.extractFromBitmap(cover) else null
        fun tint(dark: Boolean) = buildCloudyColors(
            dark, preset, coverAccentLight = palette?.accentLight,
            coverAccentDark = palette?.accentDark, customAccent = custom,
        ).accent.toArgb()
        return tint(false) to tint(true)
    }

    private fun push(context: Context, state: WidgetState, cover: Bitmap?) {
        val manager = AppWidgetManager.getInstance(context) ?: return
        val active = activeSpecs(context, manager)
        largeActive = active.any { it.first.hasFavoriteAndAlbum }
        if (active.isEmpty()) return
        val before = pushed?.takeIf { it.second == (cover != null) }?.first
        val partial = before != null && before != state &&
            before.copy(progress = state.progress, lyric = state.lyric) == state
        val colors = if (partial) null else progressColors(context, cover)
        if (!partial && largeActive) {
            val app = context.applicationContext as? CloudyApp
            lyricOffsetMs = app?.repository?.loadLyricsPrefs()?.offsetFor(state.trackKey) ?: 0L
        }
        for ((spec, ids) in active) {
            if (partial) {
                val progressChanged = before?.progress != state.progress
                val lineChanged = spec.hasFavoriteAndAlbum && before?.caption != state.caption
                if (!progressChanged && !lineChanged) continue
                val views = RemoteViews(context.packageName, spec.layoutRes)
                if (progressChanged) views.setProgressBar(R.id.widget_progress, 1000, state.progress, false)
                if (lineChanged) views.setTextViewText(R.id.widget_album, state.caption)
                manager.partiallyUpdateAppWidget(ids, views)
            } else {
                // Each placed widget has its own size.
                for (id in ids) {
                    val views = buildRemoteViews(context, spec, state, cover)
                    fitToSize(views, spec.layoutRes, manager.getAppWidgetOptions(id))
                    if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.S && colors != null) {
                        views.setColorStateList(
                            R.id.widget_progress, "setProgressTintList",
                            ColorStateList.valueOf(colors.first), ColorStateList.valueOf(colors.second),
                        )
                    }
                    manager.updateAppWidget(id, views)
                }
            }
        }
        pushed = state to (cover != null)
    }

    /**
     * Hides what does not fit, from the portrait size the launcher reports (narrowest width, tallest height).
     * A launcher that reports nothing gets the whole layout.
     */
    internal fun fitToSize(views: RemoteViews, @LayoutRes layoutRes: Int, options: Bundle?) {
        val width = options?.getInt(AppWidgetManager.OPTION_APPWIDGET_MIN_WIDTH) ?: 0
        val height = options?.getInt(AppWidgetManager.OPTION_APPWIDGET_MAX_HEIGHT) ?: 0
        if (layoutRes == R.layout.widget_cloudy_medium) {
            views.setViewVisibility(R.id.widget_cover, if (width in 1 until MEDIUM_COVER_MIN_DP) View.GONE else View.VISIBLE)
        }
        if (layoutRes == R.layout.widget_cloudy_large) {
            views.setViewVisibility(R.id.widget_album, if (height in 1 until LARGE_CAPTION_MIN_DP) View.GONE else View.VISIBLE)
        }
    }

    private fun buildRemoteViews(
        context: Context,
        spec: WidgetSpec,
        state: WidgetState,
        coverBitmap: Bitmap?,
    ): RemoteViews {
        val views = RemoteViews(context.packageName, spec.layoutRes)
        views.setProgressBar(R.id.widget_progress, 1000, state.progress, false)
        // 颜色都写在布局引用的 values / values-night 资源里，不在这里写死，否则切换深浅色后不会更新。

        val title = if (state.hasTrack) state.title.ifBlank { "未知曲目" } else "Cloudy"
        val subtitle = when {
            !state.hasTrack -> if (spec.hasPrevNext) "轻触打开播放器" else "轻触打开"
            state.artist.isNotBlank() -> state.artist
            else -> com.markio520.cloudymusic.model.UNKNOWN_ARTIST
        }
        views.setTextViewText(R.id.widget_title, title)
        views.setTextViewText(R.id.widget_subtitle, subtitle)

        // 封面或默认 Cloudy 图标（2×1 不放封面，把宽度留给歌名）
        if (spec.hasPrevNext) {
            if (coverBitmap != null) {
                views.setImageViewBitmap(R.id.widget_cover, coverBitmap)
            } else {
                views.setImageViewResource(R.id.widget_cover, R.drawable.widget_cloudy_cover)
            }
        }

        // 播放 / 暂停按钮（无曲目时直接绑定 Activity PendingIntent，规避 Android 10+ 后台 Receiver BAL 拦截）
        views.setImageViewResource(
            R.id.widget_btn_play_pause,
            if (state.playing) R.drawable.widget_pause else R.drawable.widget_play,
        )
        views.setOnClickPendingIntent(
            R.id.widget_btn_play_pause,
            if (!state.hasTrack) {
                openPlayerPendingIntent(context)
            } else {
                actionPendingIntent(context, spec.providerClass, ACTION_WIDGET_PLAY_PAUSE, 101)
            },
        )

        // 上一首 / 下一首
        if (spec.hasPrevNext) {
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
            views.setTextViewText(R.id.widget_album, state.caption)

            val liked = state.favorite && state.hasTrack
            views.setImageViewResource(
                R.id.widget_btn_fav, if (liked) R.drawable.widget_heart_filled else R.drawable.widget_heart_outline,
            )
            views.setContentDescription(
                R.id.widget_btn_fav, context.getString(if (liked) R.string.widget_unlike else R.string.widget_like),
            )
            views.setOnClickPendingIntent(
                R.id.widget_btn_fav,
                actionPendingIntent(context, spec.providerClass, ACTION_WIDGET_TOGGLE_FAV, 104),
            )
        }

        // 点击小组件主体进入播放页
        views.setOnClickPendingIntent(R.id.widget_root, openPlayerPendingIntent(context))
        return views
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
        try {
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
        } catch (e: CancellationException) {
            throw e
        } catch (_: Exception) {
            null
        }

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
