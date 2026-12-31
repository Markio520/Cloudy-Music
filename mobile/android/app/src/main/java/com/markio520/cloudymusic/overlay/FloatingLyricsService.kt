package com.markio520.cloudymusic.overlay

import android.animation.ValueAnimator
import android.annotation.SuppressLint
import android.app.AppOpsManager
import android.app.Notification
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.app.Service
import android.content.Context
import android.content.Intent
import android.graphics.Canvas
import android.graphics.Color
import android.graphics.ColorFilter
import android.graphics.Matrix
import android.graphics.Paint
import android.graphics.Path
import android.graphics.PixelFormat
import android.graphics.Rect
import android.graphics.drawable.Drawable
import android.graphics.drawable.GradientDrawable
import android.graphics.drawable.Icon
import android.net.Uri
import android.os.Build
import android.os.IBinder
import android.provider.Settings
import android.text.TextUtils
import android.util.TypedValue
import android.view.Gravity
import android.view.MotionEvent
import android.view.View
import android.view.ViewConfiguration
import android.view.WindowManager
import android.widget.ImageView
import android.widget.LinearLayout
import android.widget.TextView
import androidx.core.graphics.PathParser
import com.markio520.cloudymusic.CloudyApp
import com.markio520.cloudymusic.MainActivity
import com.markio520.cloudymusic.system.NotificationAccess
import com.markio520.cloudymusic.widget.EXTRA_OPEN_NOW_PLAYING
import com.markio520.cloudymusic.data.local.CloudyDatabase
import com.markio520.cloudymusic.model.effectiveLyricPositionMs
import com.markio520.cloudymusic.model.lyricIndexAt
import com.markio520.cloudymusic.playback.PlaybackUiState
import kotlin.math.abs
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.cancel
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.combine
import kotlinx.coroutines.flow.distinctUntilChangedBy
import kotlinx.coroutines.flow.onSubscription
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import org.json.JSONObject

/**
 * N05: Desktop floating lyrics configuration persisted in kv_state (never requests permission by default).
 */
data class FloatingLyricsConfig(
    val enabled: Boolean = false,
    val locked: Boolean = false,
    val alpha: Float = 0.88f,
    val fontSizeSp: Float = 16f,
    val textColorHex: String = "#FFFFFF",
    val twoLines: Boolean = true,
    val showTranslation: Boolean = true,
    val hideWhenPaused: Boolean = true,
    val posY: Int = 180,
    val style: FloatingStyle = FloatingStyle.DARK,
) {
    /** Applies the settings that differ between [shown] and [edited]; everything else stays as saved here. */
    internal fun withEdit(shown: FloatingLyricsConfig, edited: FloatingLyricsConfig) = FloatingLyricsConfig(
        enabled = if (edited.enabled != shown.enabled) edited.enabled else enabled,
        locked = if (edited.locked != shown.locked) edited.locked else locked,
        alpha = if (edited.alpha != shown.alpha) edited.alpha else alpha,
        fontSizeSp = if (edited.fontSizeSp != shown.fontSizeSp) edited.fontSizeSp else fontSizeSp,
        textColorHex = if (edited.textColorHex != shown.textColorHex) edited.textColorHex else textColorHex,
        twoLines = if (edited.twoLines != shown.twoLines) edited.twoLines else twoLines,
        showTranslation = if (edited.showTranslation != shown.showTranslation) edited.showTranslation else showTranslation,
        hideWhenPaused = if (edited.hideWhenPaused != shown.hideWhenPaused) edited.hideWhenPaused else hideWhenPaused,
        posY = posY,
        style = if (edited.style != shown.style) edited.style else style,
    )

    /** The chosen colour, dark enough to read where the capsule is light. */
    internal fun shownTextColor(): Int {
        val chosen = runCatching { Color.parseColor(textColorHex) }.getOrDefault(Color.WHITE)
        if (style != FloatingStyle.LIGHT) return chosen
        if (chosen == Color.WHITE) return Color.rgb(29, 29, 31)
        return Color.rgb(Color.red(chosen) * 2 / 5, Color.green(chosen) * 2 / 5, Color.blue(chosen) * 2 / 5)
    }

    /**
     * The system swallows touches that pass through a click-through window more opaque than
     * [maximumObscuring], so a locked window has to stay at or below it.
     */
    internal fun windowAlpha(maximumObscuring: Float): Float = if (locked) minOf(alpha, maximumObscuring) else alpha

    fun toJson(): String = JSONObject().apply {
        put("enabled", enabled)
        put("locked", locked)
        put("alpha", alpha.toDouble())
        put("fontSizeSp", fontSizeSp.toDouble())
        put("textColorHex", textColorHex)
        put("twoLines", twoLines)
        put("showTranslation", showTranslation)
        put("hideWhenPaused", hideWhenPaused)
        put("posY", posY)
        put("style", style.name)
    }.toString()

    companion object {
        const val KV_KEY = "floating_lyrics_config_v1"

        fun fromJson(raw: String?): FloatingLyricsConfig {
            if (raw.isNullOrBlank()) return FloatingLyricsConfig()
            return runCatching {
                val o = JSONObject(raw)
                FloatingLyricsConfig(
                    enabled = o.optBoolean("enabled", false),
                    locked = o.optBoolean("locked", false),
                    alpha = o.optDouble("alpha", 0.88).toFloat().coerceIn(0.35f, 1f),
                    fontSizeSp = o.optDouble("fontSizeSp", 16.0).toFloat().coerceIn(12f, 28f),
                    textColorHex = o.optString("textColorHex", "#FFFFFF").ifBlank { "#FFFFFF" },
                    twoLines = o.optBoolean("twoLines", true),
                    showTranslation = o.optBoolean("showTranslation", true),
                    hideWhenPaused = o.optBoolean("hideWhenPaused", true),
                    posY = o.optInt("posY", 180),
                    style = FloatingStyle.entries.firstOrNull { it.name == o.optString("style") } ?: FloatingStyle.DARK,
                )
            }.getOrDefault(FloatingLyricsConfig())
        }

        fun load(db: CloudyDatabase): FloatingLyricsConfig = fromJson(db.getState(KV_KEY))

        fun save(db: CloudyDatabase, config: FloatingLyricsConfig) {
            db.putState(KV_KEY, config.toJson())
        }
    }
}

/** 桌面歌词样式. [capsule] is the ARGB behind the text; without one the text carries its own shadow. */
enum class FloatingStyle(val label: String, val capsule: Long) {
    DARK("深色胶囊", 0xAA121216),
    LIGHT("浅色胶囊", 0xE6FFFFFF),
    OUTLINE("无底描边", 0x00000000),
}

object FloatingLyricsPermission {
    internal const val CHANNEL = "floating_lyrics"

    internal fun canLock(context: Context): Boolean =
        NotificationAccess.current(context) == NotificationAccess.GRANTED &&
            context.getSystemService(NotificationManager::class.java).getNotificationChannel(CHANNEL)?.importance !=
                NotificationManager.IMPORTANCE_NONE

    internal fun notificationSettings(context: Context): Intent {
        val blocked = context.getSystemService(NotificationManager::class.java)
            .getNotificationChannel(CHANNEL)?.importance == NotificationManager.IMPORTANCE_NONE
        return Intent(if (blocked) Settings.ACTION_CHANNEL_NOTIFICATION_SETTINGS else Settings.ACTION_APP_NOTIFICATION_SETTINGS)
            .putExtra(Settings.EXTRA_APP_PACKAGE, context.packageName)
            .putExtra(Settings.EXTRA_CHANNEL_ID, CHANNEL)
            .addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)
    }

    fun canDrawOverlays(context: Context): Boolean {
        return Settings.canDrawOverlays(context)
    }

    fun buildPermissionIntent(context: Context): Intent {
        return Intent(
            Settings.ACTION_MANAGE_OVERLAY_PERMISSION,
            Uri.parse("package:${context.packageName}"),
        ).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)
    }

    fun syncService(context: Context, config: FloatingLyricsConfig): Boolean {
        if (!config.enabled) {
            context.stopService(Intent(context, FloatingLyricsService::class.java))
            return true
        }
        if (!canDrawOverlays(context)) {
            context.stopService(Intent(context, FloatingLyricsService::class.java))
            return false
        }
        val intent = Intent(context, FloatingLyricsService::class.java)
        return runCatching { context.startService(intent) != null }.getOrDefault(false)
    }
}

/** What the window shows, with the time the line takes, so that a long one can move along with it. */
internal data class FloatingLine(
    val primary: String,
    val secondary: String,
    val startMs: Long = 0L,
    val durationMs: Long = 0L,
    val playing: Boolean = false,
)

internal fun floatingLine(state: PlaybackUiState, config: FloatingLyricsConfig, offsetMs: Long): FloatingLine? {
    val track = state.currentTrack ?: return null
    if (config.hideWhenPaused && !state.isPlaying) return null
    val lyrics = state.lyrics
    val index = lyricIndexAt(lyrics, effectiveLyricPositionMs(state.positionMs, offsetMs))
    val line = lyrics.getOrNull(index)
    val next = lyrics.getOrNull(index + 1)
    return FloatingLine(
        primary = line?.text?.takeIf { it.isNotBlank() } ?: track.title,
        secondary = when {
            !config.twoLines -> ""
            line == null -> track.artist
            config.showTranslation && line.translation.isNotBlank() -> line.translation
            else -> next?.text.orEmpty()
        },
        startMs = line?.startMs ?: 0L,
        durationMs = when {
            line == null -> 0L
            line.endMs > line.startMs -> line.endMs - line.startMs
            next != null -> (next.startMs - line.startMs).coerceAtLeast(0L)
            else -> 0L
        },
        playing = state.isPlaying,
    )
}

/** Shows the start of a line for a moment, moves evenly and stands at its end. */
internal fun lineShift(overflowPx: Int, fraction: Float): Int =
    (overflowPx * ((fraction - 0.15f) / 0.7f).coerceIn(0f, 1f)).toInt()

/**
 * One lyric line. Wider than the window, it moves within the time it is sung; without a time it wraps.
 */
@SuppressLint("ViewConstructor", "AppCompatCustomView")
private class LineView(context: Context, private val maxWidthPx: Int) : TextView(context) {
    private var motion: ValueAnimator? = null

    init {
        maxWidth = maxWidthPx
    }

    fun show(line: String, elapsedMs: Long, durationMs: Long, playing: Boolean) {
        motion?.cancel()
        motion = null
        val overflow = (paint.measureText(line) - (maxWidthPx - paddingLeft - paddingRight)).toInt()
        val moves = overflow > 0 && durationMs > 0L && ValueAnimator.areAnimatorsEnabled()
        maxLines = if (overflow > 0 && !moves) 2 else 1
        ellipsize = if (moves) null else TextUtils.TruncateAt.END
        setHorizontallyScrolling(moves)
        gravity = if (moves) Gravity.START else Gravity.CENTER
        text = line
        scrollTo(0, 0)
        if (!moves) return
        fun at(fraction: Float) = scrollTo(lineShift(overflow, fraction), 0)
        at(elapsedMs.toFloat() / durationMs)
        if (playing) motion = ValueAnimator.ofFloat(0f, 1f).apply {
            duration = durationMs
            interpolator = null
            addUpdateListener { at(it.animatedFraction) }
            start()
            currentPlayTime = elapsedMs.coerceIn(0L, durationMs)
        }
    }

    override fun onDetachedFromWindow() {
        motion?.cancel()
        super.onDetachedFromWindow()
    }
}

/** The app's line icons for views, which cannot use the Compose ones. */
private class LineIcon(data: String, private val filled: Boolean) : Drawable() {
    private val source = PathParser.createPathFromPathData(data)
    private val path = Path()
    private val paint = Paint(Paint.ANTI_ALIAS_FLAG).apply {
        color = Color.WHITE
        style = if (filled) Paint.Style.FILL else Paint.Style.STROKE
        strokeCap = Paint.Cap.ROUND
        strokeJoin = Paint.Join.ROUND
    }

    override fun onBoundsChange(bounds: Rect) {
        val scale = bounds.width() / 24f
        paint.strokeWidth = 1.8f * scale
        source.transform(Matrix().apply { setScale(scale, scale); postTranslate(bounds.left.toFloat(), bounds.top.toFloat()) }, path)
    }

    override fun draw(canvas: Canvas) = canvas.drawPath(path, paint)
    override fun setAlpha(alpha: Int) { paint.alpha = alpha }
    override fun setColorFilter(filter: ColorFilter?) { paint.colorFilter = filter }
    @Deprecated("Deprecated in Java")
    override fun getOpacity(): Int = PixelFormat.TRANSLUCENT

    companion object {
        fun previous() = LineIcon("M19.5 5.6v12.8a1 1 0 0 1-1.55.83l-9.4-6.4a1 1 0 0 1 0-1.66l9.4-6.4a1 1 0 0 1 1.55.83zM6.5 5H4.7a.7.7 0 0 0-.7.7v12.6a.7.7 0 0 0 .7.7h1.8a.7.7 0 0 0 .7-.7V5.7a.7.7 0 0 0-.7-.7z", true)
        fun next() = LineIcon("M4.5 5.6v12.8a1 1 0 0 0 1.55.83l9.4-6.4a1 1 0 0 0 0-1.66l-9.4-6.4a1 1 0 0 0-1.55.83zM17.5 5h1.8a.7.7 0 0 1 .7.7v12.6a.7.7 0 0 1-.7.7h-1.8a.7.7 0 0 1-.7-.7V5.7a.7.7 0 0 1 .7-.7z", true)
        fun play() = LineIcon("M8 5.2v13.6a1 1 0 0 0 1.5.86l11-6.8a1 1 0 0 0 0-1.72l-11-6.8A1 1 0 0 0 8 5.2z", true)
        fun pause() = LineIcon("M7 4.5h3a1 1 0 0 1 1 1v13a1 1 0 0 1-1 1H7a1 1 0 0 1-1-1v-13a1 1 0 0 1 1-1zM14 4.5h3a1 1 0 0 1 1 1v13a1 1 0 0 1-1 1h-3a1 1 0 0 1-1-1v-13a1 1 0 0 1 1-1z", true)
        fun lock() = LineIcon("M6 10.5h12v9.5H6zM8.5 10.5V8a3.5 3.5 0 0 1 7 0v2.5", false)
        fun player() = LineIcon("M14 4h6v6M20 4l-9 9M10 5H5v14h14v-5", false)
        fun close() = LineIcon("M6.5 6.5l11 11M17.5 6.5l-11 11", false)
    }
}

/**
 * Lightweight, permission-gated desktop floating lyrics overlay service. A tap brings up the controls. Locked, the
 * window lets touches through and is unlocked from its notification or the app. Stops when disabled, when the
 * permission is revoked, and with playback once the app has been swiped away.
 */
class FloatingLyricsService : Service() {

    private val scope = CoroutineScope(SupervisorJob() + Dispatchers.Main.immediate)
    private var windowManager: WindowManager? = null
    private var overlayView: LinearLayout? = null
    private var primaryText: LineView? = null
    private var secondaryText: LineView? = null
    private var controls: LinearLayout? = null
    private var playButton: ImageView? = null
    private var layoutParams: WindowManager.LayoutParams? = null
    private var config: FloatingLyricsConfig = FloatingLyricsConfig()

    private var displayJob: Job? = null
    private var controlsJob: Job? = null
    private val permissionsChanged = AppOpsManager.OnOpChangedListener { _, _ ->
        if (!FloatingLyricsPermission.canDrawOverlays(this)) stopSelf()
    }

    override fun onBind(intent: Intent?): IBinder? = null

    override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int {
        val app = application as CloudyApp
        val unlock = intent?.action == ACTION_UNLOCK
        displayJob?.cancel()
        displayJob = scope.launch {
            config = withContext(Dispatchers.IO) {
                val saved = FloatingLyricsConfig.load(app.repository.db)
                if (saved.locked && (unlock || !FloatingLyricsPermission.canLock(app))) {
                    saved.copy(locked = false).also { FloatingLyricsConfig.save(app.repository.db, it) }
                } else saved
            }
            if (!config.enabled || !FloatingLyricsPermission.canDrawOverlays(this@FloatingLyricsService)) {
                stopSelf()
                return@launch
            }
            showUnlockNotice()
            ensureOverlayAttached()
            applyConfigToView()
            val view = overlayView ?: return@launch
            val prefs = app.repository.lyricsPrefs.onSubscription { emit(withContext(Dispatchers.IO) { app.repository.loadLyricsPrefs() }) }
            combine(app.playback.state, app.playback.progress, prefs) { playing, progress, lyricsPrefs ->
                val withPos = playing.copy(positionMs = progress.positionMs, bufferedPositionMs = progress.bufferedPositionMs)
                val st = if (lyricsPrefs.hideCredits) {
                    withPos.copy(lyrics = com.markio520.cloudymusic.model.withoutCredits(withPos.lyrics))
                } else {
                    withPos
                }
                val offset = lyricsPrefs.offsetFor(st.currentTrack?.identityKey.orEmpty())
                floatingLine(st, config, offset) to effectiveLyricPositionMs(st.positionMs, offset)
            }.distinctUntilChangedBy { it.first }.collect { (line, position) ->
                view.visibility = if (line == null) View.GONE else View.VISIBLE
                if (line == null) return@collect
                primaryText?.show(line.primary, position - line.startMs, line.durationMs, line.playing)
                secondaryText?.show(line.secondary, position - line.startMs, line.durationMs, line.playing)
                secondaryText?.visibility = if (line.secondary.isNotBlank()) View.VISIBLE else View.GONE
                showPlaying(line.playing)
            }
        }
        return START_NOT_STICKY
    }

    override fun onCreate() {
        super.onCreate()
        (application as CloudyApp).playback.overlayVisible = true
        windowManager = getSystemService(Context.WINDOW_SERVICE) as? WindowManager
        getSystemService(AppOpsManager::class.java).startWatchingMode(
            AppOpsManager.OPSTR_SYSTEM_ALERT_WINDOW, packageName, permissionsChanged,
        )
    }

    private fun clampY(y: Int): Int = y.coerceIn(0,
        (resources.displayMetrics.heightPixels - (overlayView?.height ?: 140)).coerceAtLeast(0))

    private fun dp(value: Int): Int = (value * resources.displayMetrics.density).toInt()

    private fun showPlaying(playing: Boolean) {
        playButton?.apply {
            setImageDrawable(if (playing) LineIcon.pause() else LineIcon.play())
            contentDescription = if (playing) "暂停" else "播放"
        }
    }

    private fun save(change: FloatingLyricsConfig) {
        config = change
        val db = (application as CloudyApp).repository.db
        scope.launch(Dispatchers.IO) { FloatingLyricsConfig.save(db, change) }
    }

    /** Shows the buttons for a while, or puts them away. */
    private fun toggleControls(show: Boolean = controls?.visibility != View.VISIBLE) {
        controlsJob?.cancel()
        controls?.visibility = if (show) View.VISIBLE else View.GONE
        if (show) controlsJob = scope.launch {
            delay(CONTROLS_MS)
            controls?.visibility = View.GONE
        }
    }

    private fun buildControls(): LinearLayout {
        val playback = (application as CloudyApp).playback
        val row = LinearLayout(this).apply {
            orientation = LinearLayout.HORIZONTAL
            visibility = View.GONE
        }
        fun button(icon: Drawable, label: String, action: () -> Unit) = ImageView(this).apply {
            setImageDrawable(icon)
            contentDescription = label
            setPadding(dp(12), dp(12), dp(12), dp(12))
            setOnClickListener {
                toggleControls(show = true)
                action()
            }
            row.addView(this, LinearLayout.LayoutParams(dp(44), dp(44)))
        }
        button(LineIcon.previous(), "上一首") { playback.skipToPrevious() }
        playButton = button(LineIcon.play(), "播放") { playback.togglePlayPause() }
        button(LineIcon.next(), "下一首") { playback.skipToNext() }
        button(LineIcon.player(), "返回播放页") {
            startActivity(Intent(this, MainActivity::class.java)
                .putExtra(EXTRA_OPEN_NOW_PLAYING, true)
                .addFlags(Intent.FLAG_ACTIVITY_NEW_TASK or Intent.FLAG_ACTIVITY_SINGLE_TOP or Intent.FLAG_ACTIVITY_CLEAR_TOP))
            toggleControls(show = false)
        }
        button(LineIcon.lock(), "锁定位置（防误触）") {
            if (!FloatingLyricsPermission.canLock(this)) {
                android.widget.Toast.makeText(this, "请先允许悬浮歌词通知，锁定后可从通知解锁", android.widget.Toast.LENGTH_LONG).show()
                runCatching { startActivity(FloatingLyricsPermission.notificationSettings(this)) }
                return@button
            }
            if (runCatching { postUnlockNotice(getSystemService(NotificationManager::class.java)) }.isFailure) {
                android.widget.Toast.makeText(this, "无法显示解锁通知，已保留触摸操作", android.widget.Toast.LENGTH_SHORT).show()
                return@button
            }
            save(config.copy(locked = true))
            toggleControls(show = false)
            applyConfigToView()
        }
        button(LineIcon.close(), "关闭悬浮歌词") {
            val db = (application as CloudyApp).repository.db
            scope.launch {
                withContext(Dispatchers.IO) { FloatingLyricsConfig.save(db, config.copy(enabled = false)) }
                stopSelf()
            }
        }
        return row
    }

    @SuppressLint("ClickableViewAccessibility")
    private fun ensureOverlayAttached() {
        if (overlayView != null) return
        val wm = windowManager ?: return
        val container = LinearLayout(this).apply {
            orientation = LinearLayout.VERTICAL
            gravity = Gravity.CENTER_HORIZONTAL
            setPadding(dp(14), dp(8), dp(14), dp(8))
            background = GradientDrawable().apply { cornerRadius = dp(12).toFloat() }
        }
        val lineWidth = resources.displayMetrics.run { minOf(widthPixels, heightPixels) } - dp(28 + 24)
        val pText = LineView(this, lineWidth)
        val sText = LineView(this, lineWidth)
        container.addView(pText)
        container.addView(sText)
        container.addView(buildControls().also { controls = it })

        val params = WindowManager.LayoutParams(
            WindowManager.LayoutParams.WRAP_CONTENT,
            WindowManager.LayoutParams.WRAP_CONTENT,
            WindowManager.LayoutParams.TYPE_APPLICATION_OVERLAY,
            windowFlags(),
            PixelFormat.TRANSLUCENT,
        ).apply {
            gravity = Gravity.TOP or Gravity.CENTER_HORIZONTAL
            y = clampY(config.posY)
            alpha = windowAlpha()
        }

        var initialY = 0
        var touchStartY = 0f
        var dragged = false
        val slop = ViewConfiguration.get(this).scaledTouchSlop
        container.setOnClickListener { toggleControls() }
        container.contentDescription = "悬浮歌词"
        container.setOnTouchListener { _, event ->
            when (event.action) {
                MotionEvent.ACTION_DOWN -> {
                    initialY = params.y
                    touchStartY = event.rawY
                    dragged = false
                }
                MotionEvent.ACTION_MOVE -> {
                    val distance = event.rawY - touchStartY
                    if (abs(distance) > slop) dragged = true
                    if (dragged) {
                        params.y = clampY(initialY + distance.toInt())
                        runCatching { wm.updateViewLayout(container, params) }
                    }
                }
                MotionEvent.ACTION_UP -> if (dragged) save(config.copy(posY = params.y)) else container.performClick()
            }
            true
        }

        runCatching {
            wm.addView(container, params)
            overlayView = container
            primaryText = pText
            secondaryText = sText
            layoutParams = params
        }.onFailure {
            stopSelf()
        }
    }

    private fun windowFlags(): Int = WindowManager.LayoutParams.FLAG_NOT_FOCUSABLE or
        WindowManager.LayoutParams.FLAG_LAYOUT_IN_SCREEN or
        if (config.locked) WindowManager.LayoutParams.FLAG_NOT_TOUCHABLE else 0

    private fun windowAlpha(): Float = config.windowAlpha(
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.S) {
            getSystemService(android.hardware.input.InputManager::class.java).maximumObscuringOpacityForTouch
        } else 1f,
    )

    private fun applyConfigToView() {
        val view = overlayView ?: return
        val params = layoutParams ?: return
        val parsedColor = config.shownTextColor()
        (view.background as? GradientDrawable)?.setColor(config.style.capsule.toInt())
        listOfNotNull(primaryText, secondaryText).forEach {
            if (config.style == FloatingStyle.OUTLINE) it.setShadowLayer(dp(3).toFloat(), 0f, 0f, Color.BLACK)
            else it.setShadowLayer(0f, 0f, 0f, 0)
        }
        // The buttons are white line art: on a light or missing capsule they need their own colour or backing.
        controls?.let { row ->
            val tint = if (config.style == FloatingStyle.LIGHT) Color.rgb(29, 29, 31) else Color.WHITE
            for (i in 0 until row.childCount) (row.getChildAt(i) as ImageView).setColorFilter(tint)
            row.background = if (config.style != FloatingStyle.OUTLINE) null else GradientDrawable().apply {
                cornerRadius = dp(12).toFloat()
                setColor(FloatingStyle.DARK.capsule.toInt())
            }
        }
        params.alpha = windowAlpha()
        primaryText?.apply {
            setTextSize(TypedValue.COMPLEX_UNIT_SP, config.fontSizeSp)
            setTextColor(parsedColor)
        }
        secondaryText?.apply {
            setTextSize(TypedValue.COMPLEX_UNIT_SP, (config.fontSizeSp - 2.5f).coerceAtLeast(11f))
            setTextColor(Color.argb(210, Color.red(parsedColor), Color.green(parsedColor), Color.blue(parsedColor)))
        }
        params.flags = windowFlags()
        params.y = clampY(config.posY)
        runCatching { windowManager?.updateViewLayout(view, params) }
    }

    /** A locked window takes no touches, so the way back is a notification. */
    private fun showUnlockNotice() {
        val manager = getSystemService(NotificationManager::class.java)
        if (!config.locked) return manager.cancel(UNLOCK_ID)
        if (!FloatingLyricsPermission.canLock(this) || runCatching { postUnlockNotice(manager) }.isFailure) {
            save(config.copy(locked = false))
        }
    }

    private fun postUnlockNotice(manager: NotificationManager) {
        if (Build.VERSION.SDK_INT >= 33 &&
            checkSelfPermission(android.Manifest.permission.POST_NOTIFICATIONS) != android.content.pm.PackageManager.PERMISSION_GRANTED
        ) throw SecurityException("未授予解锁通知权限")
        manager.createNotificationChannel(NotificationChannel(CHANNEL, "悬浮歌词", NotificationManager.IMPORTANCE_LOW))
        val unlock = PendingIntent.getService(
            this,
            UNLOCK_ID,
            Intent(this, FloatingLyricsService::class.java).setAction(ACTION_UNLOCK),
            PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE,
        )
        manager.notify(
            UNLOCK_ID,
            Notification.Builder(this, CHANNEL)
                .setSmallIcon(android.R.drawable.ic_lock_lock)
                .setContentTitle("悬浮歌词已锁定")
                .setOngoing(true)
                .setContentIntent(unlock)
                .addAction(Notification.Action.Builder(null as Icon?, "解锁", unlock).build())
                .build(),
        )
    }

    /** Swiped away while music plays: the lyrics stay as long as the playback service does, which stops them. */
    override fun onTaskRemoved(rootIntent: Intent?) {
        if (!(application as CloudyApp).playback.state.value.isPlaying) stopSelf()
        super.onTaskRemoved(rootIntent)
    }

    override fun onConfigurationChanged(newConfig: android.content.res.Configuration) {
        super.onConfigurationChanged(newConfig)
        applyConfigToView()
    }

    override fun onDestroy() {
        (application as CloudyApp).playback.overlayVisible = false
        getSystemService(AppOpsManager::class.java).stopWatchingMode(permissionsChanged)
        getSystemService(NotificationManager::class.java).cancel(UNLOCK_ID)
        overlayView?.let { v -> runCatching { windowManager?.removeView(v) } }
        overlayView = null
        primaryText = null
        secondaryText = null
        scope.cancel()
        super.onDestroy()
    }

    private companion object {
        const val ACTION_UNLOCK = "com.markio520.cloudymusic.overlay.UNLOCK"
        const val CHANNEL = FloatingLyricsPermission.CHANNEL
        const val UNLOCK_ID = 1003
        const val CONTROLS_MS = 4_000L
    }
}
