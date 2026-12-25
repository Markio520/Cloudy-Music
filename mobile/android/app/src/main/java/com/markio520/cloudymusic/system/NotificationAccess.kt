package com.markio520.cloudymusic.system

import android.Manifest
import android.app.Activity
import android.content.Context
import android.content.Intent
import android.content.pm.PackageManager
import android.os.Build
import android.provider.Settings
import androidx.core.app.NotificationManagerCompat
import androidx.core.content.ContextCompat

/** Whether download notifications can be shown. The playback card is exempt and never needs this. */
enum class NotificationAccess {
    GRANTED,

    /** The system dialog may be shown (it stays silent once the user has refused for good). */
    CAN_ASK,

    /** Only the system settings can turn them on. */
    SETTINGS,
    ;

    companion object {
        /** [permission]: the runtime permission, null before Android 13. [enabled]: the app's switch in the system settings. */
        fun of(permission: Boolean?, enabled: Boolean): NotificationAccess = when {
            permission == false -> CAN_ASK
            enabled -> GRANTED
            else -> SETTINGS
        }

        fun current(context: Context): NotificationAccess = of(
            permission = if (Build.VERSION.SDK_INT < 33) null
            else ContextCompat.checkSelfPermission(context, Manifest.permission.POST_NOTIFICATIONS) == PackageManager.PERMISSION_GRANTED,
            enabled = NotificationManagerCompat.from(context).areNotificationsEnabled(),
        )

        /** Refused once already: ask again only when the user taps for it. */
        fun refusedBefore(activity: Activity?): Boolean = Build.VERSION.SDK_INT >= 33 &&
            activity?.shouldShowRequestPermissionRationale(Manifest.permission.POST_NOTIFICATIONS) == true

        fun openSettings(context: Context) {
            context.startActivity(
                Intent(Settings.ACTION_APP_NOTIFICATION_SETTINGS).putExtra(Settings.EXTRA_APP_PACKAGE, context.packageName),
            )
        }
    }
}
