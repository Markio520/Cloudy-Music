package com.markio520.cloudymusic.ui.theme

import android.content.Context
import android.content.res.Configuration
import com.markio520.cloudymusic.model.ThemePreference

/**
 * The chosen 外观 in a file small enough to read before the first frame. The library database stays the
 * source; this copy only keeps the start from flashing the other theme.
 */
class StartTheme(private val context: Context) {
    private val prefs get() = context.getSharedPreferences("start", Context.MODE_PRIVATE)

    fun load(): ThemePreference =
        ThemePreference.entries.firstOrNull { it.name == prefs.getString("theme", null) } ?: ThemePreference.SYSTEM

    fun save(theme: ThemePreference) = prefs.edit().putString("theme", theme.name).apply()

    /** Same colours as `window_background`, which only knows the system's setting. */
    fun windowColor(): Int = if (isDark(load(), context.resources.configuration)) 0xFF141416.toInt() else 0xFFFFFFFF.toInt()
}

internal fun isDark(theme: ThemePreference, configuration: Configuration): Boolean = when (theme) {
    ThemePreference.DARK -> true
    ThemePreference.LIGHT -> false
    ThemePreference.SYSTEM -> configuration.uiMode and Configuration.UI_MODE_NIGHT_MASK == Configuration.UI_MODE_NIGHT_YES
}
