package com.markio520.cloudymusic.overlay

import android.annotation.SuppressLint
import android.app.Service
import android.app.AppOpsManager
import android.text.TextUtils
import kotlinx.coroutines.Job
import kotlinx.coroutines.withContext
import kotlinx.coroutines.flow.map
import kotlinx.coroutines.flow.distinctUntilChanged
import com.markio520.cloudymusic.model.effectiveLyricPositionMs
import android.content.Context
import android.content.Intent
import android.graphics.Color
import android.graphics.PixelFormat
import android.graphics.drawable.GradientDrawable
import android.net.Uri
import android.os.Build
import android.os.IBinder
import android.provider.Settings
import android.util.TypedValue
import android.view.Gravity
import android.view.MotionEvent
import android.view.View
import android.view.WindowManager
import android.widget.LinearLayout
import android.widget.TextView
import com.markio520.cloudymusic.CloudyApp
import com.markio520.cloudymusic.data.local.CloudyDatabase
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.cancel
import kotlinx.coroutines.flow.collectLatest
import kotlinx.coroutines.launch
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
    )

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
                )
            }.getOrDefault(FloatingLyricsConfig())
        }

        fun load(db: CloudyDatabase): FloatingLyricsConfig = fromJson(db.getState(KV_KEY))

        fun save(db: CloudyDatabase, config: FloatingLyricsConfig) {
            db.putState(KV_KEY, config.toJson())
        }
    }
}

object FloatingLyricsPermission {
    fun canDrawOverlays(context: Context): Boolean {
        return if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.M) {
            Settings.canDrawOverlays(context)
        } else {
            true
        }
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

/**
 * Lightweight, permission-gated desktop floating lyrics overlay service.
 * Stops cleanly when disabled, permission is revoked, or app exits.
 */
class FloatingLyricsService : Service() {

    private val scope = CoroutineScope(SupervisorJob() + Dispatchers.Main.immediate)
    private var windowManager: WindowManager? = null
    private var overlayView: LinearLayout? = null
    private var primaryText: TextView? = null
    private var secondaryText: TextView? = null
    private var layoutParams: WindowManager.LayoutParams? = null
    private var config: FloatingLyricsConfig = FloatingLyricsConfig()

    private var displayJob: Job? = null
    private val permissionsChanged = AppOpsManager.OnOpChangedListener { _, _ ->
        if (!FloatingLyricsPermission.canDrawOverlays(this)) stopSelf()
    }

    override fun onBind(intent: Intent?): IBinder? = null

    override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int {
        val app = application as CloudyApp
        displayJob?.cancel()
        displayJob = scope.launch {
            config = withContext(Dispatchers.IO) { FloatingLyricsConfig.load(app.repository.db) }
            if (!config.enabled || !FloatingLyricsPermission.canDrawOverlays(this@FloatingLyricsService)) {
                stopSelf()
                return@launch
            }
            ensureOverlayAttached()
            applyConfigToView()
            val view = overlayView ?: return@launch
            var offsetKey: String? = null
            var offset = 0L
            app.playback.state.map { st ->
                val track = st.currentTrack ?: return@map null
                if (config.hideWhenPaused && !st.isPlaying) return@map null
                if (offsetKey != track.identityKey) {
                    offsetKey = track.identityKey
                    offset = withContext(Dispatchers.IO) {
                        app.repository.loadLyricsPrefs().offsetFor(track.identityKey)
                    }
                }
                val pos = effectiveLyricPositionMs(st.positionMs, offset)
                val lyrics = st.lyrics
                val index = lyrics.binarySearchBy(pos) { it.startMs }.let { if (it < 0) -it - 2 else it }
                val line = lyrics.getOrNull(index)
                val primary = line?.text?.takeIf { it.isNotBlank() } ?: track.title
                val secondary = when {
                    !config.twoLines -> ""
                    line == null -> track.artist
                    config.showTranslation && line.translation.isNotBlank() -> line.translation
                    else -> lyrics.getOrNull(index + 1)?.text.orEmpty()
                }
                primary to secondary
            }.distinctUntilChanged().collectLatest { lines ->
                view.visibility = if (lines == null) View.GONE else View.VISIBLE
                if (lines != null) {
                    primaryText?.text = lines.first
                    secondaryText?.text = lines.second
                    secondaryText?.visibility = if (lines.second.isNotBlank()) View.VISIBLE else View.GONE
                }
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

    @SuppressLint("ClickableViewAccessibility")
    private fun ensureOverlayAttached() {
        if (overlayView != null) return
        val wm = windowManager ?: return
        val container = LinearLayout(this).apply {
            orientation = LinearLayout.VERTICAL
            gravity = Gravity.CENTER_HORIZONTAL
            val density = resources.displayMetrics.density
            setPadding((14 * density).toInt(), (8 * density).toInt(), (14 * density).toInt(), (8 * density).toInt())
            background = GradientDrawable().apply {
                cornerRadius = 12 * density
                setColor(Color.argb(170, 18, 18, 22))
            }
        }
        val pText = TextView(this).apply {
            gravity = Gravity.CENTER
            maxLines = 1
            ellipsize = TextUtils.TruncateAt.END
        }
        val sText = TextView(this).apply {
            gravity = Gravity.CENTER
            maxLines = 1
            ellipsize = TextUtils.TruncateAt.END
        }
        container.addView(pText)
        container.addView(sText)

        val type = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) {
            WindowManager.LayoutParams.TYPE_APPLICATION_OVERLAY
        } else {
            @Suppress("DEPRECATION")
            WindowManager.LayoutParams.TYPE_PHONE
        }
        val flags = WindowManager.LayoutParams.FLAG_NOT_FOCUSABLE or
            WindowManager.LayoutParams.FLAG_LAYOUT_IN_SCREEN or
            if (config.locked) WindowManager.LayoutParams.FLAG_NOT_TOUCHABLE else 0
        val params = WindowManager.LayoutParams(
            WindowManager.LayoutParams.WRAP_CONTENT,
            WindowManager.LayoutParams.WRAP_CONTENT,
            type,
            flags,
            PixelFormat.TRANSLUCENT,
        ).apply {
            gravity = Gravity.TOP or Gravity.CENTER_HORIZONTAL
            y = clampY(config.posY)
            alpha = windowAlpha()
        }

        var initialY = 0
        var touchStartY = 0f
        container.setOnTouchListener { _, event ->
            if (config.locked) return@setOnTouchListener false
            when (event.action) {
                MotionEvent.ACTION_DOWN -> {
                    initialY = params.y
                    touchStartY = event.rawY
                    true
                }
                MotionEvent.ACTION_MOVE -> {
                    params.y = clampY(initialY + (event.rawY - touchStartY).toInt())
                    runCatching { wm.updateViewLayout(container, params) }
                    true
                }
                MotionEvent.ACTION_UP -> {
                    config = config.copy(posY = params.y)
                    val app = application as CloudyApp
                    scope.launch(Dispatchers.IO) {
                        FloatingLyricsConfig.save(app.repository.db, config)
                    }
                    true
                }
                else -> false
            }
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

    private fun windowAlpha(): Float = config.windowAlpha(
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.S) {
            getSystemService(android.hardware.input.InputManager::class.java).maximumObscuringOpacityForTouch
        } else 1f,
    )

    private fun applyConfigToView() {
        val view = overlayView ?: return
        val params = layoutParams ?: return
        val parsedColor = runCatching { Color.parseColor(config.textColorHex) }.getOrDefault(Color.WHITE)
        params.alpha = windowAlpha()
        primaryText?.apply {
            setTextSize(TypedValue.COMPLEX_UNIT_SP, config.fontSizeSp)
            setTextColor(parsedColor)
        }
        secondaryText?.apply {
            setTextSize(TypedValue.COMPLEX_UNIT_SP, (config.fontSizeSp - 2.5f).coerceAtLeast(11f))
            setTextColor(Color.argb(210, Color.red(parsedColor), Color.green(parsedColor), Color.blue(parsedColor)))
        }
        params.flags = WindowManager.LayoutParams.FLAG_NOT_FOCUSABLE or
            WindowManager.LayoutParams.FLAG_LAYOUT_IN_SCREEN or
            if (config.locked) WindowManager.LayoutParams.FLAG_NOT_TOUCHABLE else 0
        params.y = clampY(config.posY)
        runCatching { windowManager?.updateViewLayout(view, params) }
    }

    override fun onTaskRemoved(rootIntent: Intent?) {
        stopSelf()
        super.onTaskRemoved(rootIntent)
    }

    override fun onConfigurationChanged(newConfig: android.content.res.Configuration) {
        super.onConfigurationChanged(newConfig)
        applyConfigToView()
    }

    override fun onDestroy() {
        (application as CloudyApp).playback.overlayVisible = false
        getSystemService(AppOpsManager::class.java).stopWatchingMode(permissionsChanged)
        overlayView?.let { v -> runCatching { windowManager?.removeView(v) } }
        overlayView = null
        primaryText = null
        secondaryText = null
        scope.cancel()
        super.onDestroy()
    }
}
