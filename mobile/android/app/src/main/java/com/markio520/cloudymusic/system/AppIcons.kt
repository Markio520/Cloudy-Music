package com.markio520.cloudymusic.system

import android.content.ComponentName
import android.content.Context
import android.content.pm.PackageManager
import com.markio520.cloudymusic.R

/**
 * The launcher icons that come with the app (the same as the desktop's). Each is an activity-alias of
 * MainActivity in the manifest; exactly one of them is enabled.
 */
enum class AppIcon(private val alias: String, val label: String, val icon: Int) {
    GRADIENT("LauncherGradient", "渐变", R.mipmap.ic_launcher),
    GRADIENT_DARK("LauncherGradientDark", "深色渐变", R.mipmap.ic_launcher_gradient_dark),
    SOLID("LauncherSolid", "纯色", R.mipmap.ic_launcher_solid),
    SOLID_DARK("LauncherSolidDark", "深色纯色", R.mipmap.ic_launcher_solid_dark),
    CAT("LauncherCat", "暹罗猫", R.mipmap.ic_launcher_cat),
    ;

    private fun component(context: Context) = ComponentName(context, "com.markio520.cloudymusic.$alias")

    companion object {
        fun current(context: Context): AppIcon = entries.firstOrNull {
            context.packageManager.getComponentEnabledSetting(it.component(context)) ==
                PackageManager.COMPONENT_ENABLED_STATE_ENABLED
        } ?: GRADIENT

        fun choose(context: Context, chosen: AppIcon) {
            // The new one first: there is always an entry on the launcher.
            (listOf(chosen) + (entries - chosen)).forEach {
                context.packageManager.setComponentEnabledSetting(
                    it.component(context),
                    if (it == chosen) PackageManager.COMPONENT_ENABLED_STATE_ENABLED
                    else PackageManager.COMPONENT_ENABLED_STATE_DISABLED,
                    PackageManager.DONT_KILL_APP,
                )
            }
        }
    }
}
