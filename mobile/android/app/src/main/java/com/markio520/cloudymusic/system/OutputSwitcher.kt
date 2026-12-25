package com.markio520.cloudymusic.system

import android.content.Context
import android.media.MediaRouter2
import android.os.Build

/** The system's 输出设备 panel. Only Android 14+ gives apps a public way to open it. */
object OutputSwitcher {
    val supported: Boolean get() = Build.VERSION.SDK_INT >= Build.VERSION_CODES.UPSIDE_DOWN_CAKE

    /** False when the system did not show it. */
    fun show(context: Context): Boolean =
        Build.VERSION.SDK_INT >= Build.VERSION_CODES.UPSIDE_DOWN_CAKE &&
            runCatching { MediaRouter2.getInstance(context).showSystemOutputSwitcher() }.getOrDefault(false)
}
