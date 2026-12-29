package com.markio520.cloudymusic.ui.theme

import android.content.Context
import android.content.res.Configuration
import android.graphics.Typeface
import android.provider.Settings
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableFloatStateOf
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.compose.runtime.staticCompositionLocalOf
import androidx.compose.ui.text.font.FontFamily
import java.io.File
import java.io.InputStream

/** 界面动画: everything, without the decorative motion, or none. */
enum class MotionLevel(val label: String) { FULL("完整"), CALM("精简"), OFF("关闭") }

val fontScaleChoices: List<Pair<Float, String>> = listOf(0.9f to "90%", 1f to "100%", 1.15f to "115%", 1.3f to "130%")

private const val MAX_FONT_BYTES = 40L * 1024 * 1024

internal val LocalUiPrefs = staticCompositionLocalOf<UiPrefs?> { null }

/** Shared by the activity's recomposer and the settings rows, available before the database opens. */
class UiPrefs(private val context: Context) {
    private val prefs = context.getSharedPreferences("ui_prefs", Context.MODE_PRIVATE)
    private var currentMotion by mutableStateOf(MotionLevel.entries.firstOrNull { it.name == prefs.getString("motion", null) } ?: MotionLevel.FULL)
    private var currentScale by mutableFloatStateOf(prefs.getFloat("font_scale", 1f))
    internal var fontRevision by mutableIntStateOf(0)
        private set
    private var systemScale by mutableFloatStateOf(readSystemScale())

    private fun readSystemScale() = runCatching {
        Settings.Global.getFloat(context.contentResolver, Settings.Global.ANIMATOR_DURATION_SCALE, 1f)
    }.getOrDefault(1f).takeIf { it.isFinite() && it >= 0f } ?: 0f

    internal fun refreshSystemScale() { systemScale = readSystemScale() }
    internal val animationScale: Float get() = if (motion == MotionLevel.OFF) 0f else systemScale

    var motion: MotionLevel
        get() = currentMotion
        set(value) {
            prefs.edit().putString("motion", value.name).apply()
            currentMotion = value
        }

    /** On top of the system's font size. */
    var fontScale: Float
        get() = currentScale
        set(value) {
            prefs.edit().putFloat("font_scale", value).apply()
            currentScale = value
        }

    /** File name of the imported font, "" for the system's. */
    val fontName: String get() = if (fontFile.isFile) prefs.getString("font_name", "").orEmpty() else ""

    private val fontFile get() = File(context.filesDir, "fonts/ui_font")

    fun fontFamily(): FontFamily? =
        if (fontName.isEmpty()) null else runCatching { Typeface.Builder(fontFile).build()?.let { FontFamily(it) } }.getOrNull()

    /** Copies a TrueType or OpenType file and uses it from now on. False, and nothing changes, when it is not one. */
    fun importFont(name: String, source: InputStream): Boolean {
        fontFile.parentFile?.mkdirs()
        val part = File(fontFile.path + ".part")
        val ok = runCatching {
            part.outputStream().use { out ->
                val buffer = ByteArray(64 * 1024)
                var total = 0L
                while (true) {
                    val read = source.read(buffer)
                    if (read < 0) break
                    total += read
                    require(total <= MAX_FONT_BYTES)
                    out.write(buffer, 0, read)
                }
            }
            isFontFile(part)
        }.getOrDefault(false)
        if (!ok || !installFont(part, fontFile)) {
            part.delete()
            return false
        }
        prefs.edit().putString("font_name", name.ifBlank { "自定义字体" }).apply()
        fontRevision++
        return true
    }

    fun useSystemFont() {
        fontFile.delete()
        prefs.edit().remove("font_name").apply()
        fontRevision++
    }
}

// A native font reader can keep the validated file mapped (notably on Windows hosts).
// Never copy straight over the working font, even if the first rename was refused.
private fun installFont(part: File, target: File): Boolean {
    if (part.renameTo(target)) return true
    val staged = File(target.path + ".new")
    return try {
        part.copyTo(staged, overwrite = true)
        staged.renameTo(target)
    } catch (_: java.io.IOException) {
        false
    } finally {
        staged.delete()
        part.delete()
    }
}

/** The first four bytes of TrueType, OpenType and collection files, and then Android has to accept it. */
private fun isFontFile(file: File): Boolean {
    val head = ByteArray(4)
    if (file.inputStream().use { it.read(head) } != 4) return false
    val tag = head.joinToString("") { "%02x".format(it) }
    if (tag !in setOf("00010000", "4f54544f", "74746366", "74727565")) return false
    return runCatching { Typeface.Builder(file).build() != null }.getOrDefault(false)
}

/** The context an activity is attached to, with the chosen text size on top of the system's. */
fun Context.withFontScale(scale: Float): Context = if (scale == 1f) this else createConfigurationContext(
    Configuration().also { it.fontScale = resources.configuration.fontScale * scale },
)
