package com.markio520.cloudymusic.ui.theme

import android.graphics.Color as AndroidColor
import android.os.Build
import android.view.Window
import androidx.activity.ComponentActivity
import androidx.activity.SystemBarStyle
import androidx.activity.enableEdgeToEdge
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.toArgb
import androidx.core.view.WindowCompat

/** Icon colours of the system bars and, on Android 9 only, the solid colour behind the navigation keys. */
internal data class SystemBarLook(val lightStatusIcons: Boolean, val lightNavIcons: Boolean, val navFill: Color)

/**
 * [darkPage]: the page itself is dark (dark theme, open player, scanner). [sceneUnderStatusBar]: 首页 draws
 * its picture under the status bar, so the icons there stay white in both themes.
 */
internal fun systemBarLook(darkPage: Boolean, sceneUnderStatusBar: Boolean) = SystemBarLook(
    lightStatusIcons = darkPage || sceneUnderStatusBar,
    lightNavIcons = darkPage,
    navFill = if (darkPage) Color(0xFF141416) else Color.White,
)

/** Both bars follow [look] together; the system's own half-transparent navigation bar strip is off. */
internal fun ComponentActivity.applySystemBars(look: SystemBarLook) {
    val nav = if (Build.VERSION.SDK_INT >= 29) AndroidColor.TRANSPARENT else look.navFill.toArgb()
    enableEdgeToEdge(
        statusBarStyle = barStyle(look.lightStatusIcons, AndroidColor.TRANSPARENT),
        navigationBarStyle = barStyle(look.lightNavIcons, nav),
    )
}

private fun barStyle(lightIcons: Boolean, fill: Int) =
    if (lightIcons) SystemBarStyle.dark(fill) else SystemBarStyle.light(fill, fill)

/** Same rule for a sheet's own window: it follows the app theme, not the system one. */
@Suppress("DEPRECATION")
internal fun Window.applySheetBars(darkSheet: Boolean) {
    val look = systemBarLook(darkSheet, sceneUnderStatusBar = true)
    navigationBarColor = if (Build.VERSION.SDK_INT >= 29) AndroidColor.TRANSPARENT else look.navFill.toArgb()
    if (Build.VERSION.SDK_INT >= 29) isNavigationBarContrastEnforced = false
    WindowCompat.getInsetsController(this, decorView).run {
        isAppearanceLightStatusBars = !look.lightStatusIcons
        isAppearanceLightNavigationBars = !look.lightNavIcons
    }
}
