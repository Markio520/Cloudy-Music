package com.markio520.cloudymusic.ui

import android.Manifest
import android.os.Build
import androidx.activity.compose.LocalActivity
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.layout.padding
import androidx.compose.material3.Text
import androidx.compose.ui.text.font.FontWeight
import com.markio520.cloudymusic.ui.theme.CloudyTheme
import com.markio520.cloudymusic.ui.theme.CloudyType
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.unit.dp
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.compose.LifecycleEventEffect
import com.markio520.cloudymusic.system.NotificationAccess
import com.markio520.cloudymusic.ui.components.GroupCard
import com.markio520.cloudymusic.ui.components.GroupRow

/** Asks for the notification permission when something is downloading, unless the user has refused before. */
@Composable
fun AskForDownloadNotifications(downloading: Boolean) {
    val context = LocalContext.current
    val activity = LocalActivity.current
    var asked by rememberSaveable { mutableStateOf(false) }
    val ask = rememberLauncherForActivityResult(ActivityResultContracts.RequestPermission()) {}
    LaunchedEffect(downloading) {
        if (!downloading || asked) return@LaunchedEffect
        if (Build.VERSION.SDK_INT >= 33 && NotificationAccess.current(context) == NotificationAccess.CAN_ASK &&
            !NotificationAccess.refusedBefore(activity)) {
            asked = true
            ask.launch(Manifest.permission.POST_NOTIFICATIONS)
        }
    }
}

/** 「下载通知 · 去开启」 on the downloads page; draws nothing while notifications are on. */
@Composable
fun DownloadNotificationRow() {
    val context = LocalContext.current
    val activity = LocalActivity.current
    var access by remember { mutableStateOf(NotificationAccess.current(context)) }
    var refusedBefore by rememberSaveable { mutableStateOf(false) }
    LifecycleEventEffect(Lifecycle.Event.ON_RESUME) { access = NotificationAccess.current(context) }
    val ask = rememberLauncherForActivityResult(ActivityResultContracts.RequestPermission()) { granted ->
        access = NotificationAccess.current(context)
        // No dialog appeared (refused for good): the system settings are the only way left.
        if (!granted && !refusedBefore && !NotificationAccess.refusedBefore(activity)) {
            runCatching { NotificationAccess.openSettings(context) }
        }
    }
    if (access == NotificationAccess.GRANTED) return
    GroupCard(Modifier.padding(top = 12.dp)) {
        GroupRow(
            title = "下载通知",
            subtitle = "系统里还没打开",
            chevron = false,
            trailing = {
                Text(
                    "去开启", color = CloudyTheme.colors.accentInk, fontSize = CloudyType.Value,
                    fontWeight = FontWeight.SemiBold,
                )
            },
            onClick = {
                if (Build.VERSION.SDK_INT >= 33 && access == NotificationAccess.CAN_ASK) {
                    refusedBefore = NotificationAccess.refusedBefore(activity)
                    ask.launch(Manifest.permission.POST_NOTIFICATIONS)
                } else {
                    runCatching { NotificationAccess.openSettings(context) }
                }
            },
        )
    }
}
