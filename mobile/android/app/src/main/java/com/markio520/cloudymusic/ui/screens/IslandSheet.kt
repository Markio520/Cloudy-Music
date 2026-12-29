package com.markio520.cloudymusic.ui.screens

import android.content.Context
import android.content.Intent
import android.net.Uri
import android.provider.Settings
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.sizeIn
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.LocalTextStyle
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.unit.dp
import com.markio520.cloudymusic.ui.components.CloudyPrimaryButton
import com.markio520.cloudymusic.ui.components.CloudySheet
import com.markio520.cloudymusic.ui.theme.CloudyTheme
import com.markio520.cloudymusic.ui.theme.CloudyType

/**
 * The island is drawn by the system from the media notification; the app can only say where to look.
 * See the findings of 2026-12-25 (Xiaomi HyperOS), none of it checked on a phone.
 */
private val islandSteps = listOf(
    "播放一首歌，然后回到桌面",
    "下拉通知栏，看有没有带封面和按钮的播放卡片。没有卡片时，检查本应用的通知设置",
    "有卡片但没有岛：在系统设置里搜「岛」，打开超级岛，并允许 Cloudy",
    "仍然没有：在系统设置里把本应用的省电策略设为不限制",
)

/** This app's page of notification settings, or its details page where there is none. */
internal fun openNotificationSettings(context: Context): Boolean = listOf(
    Intent(Settings.ACTION_APP_NOTIFICATION_SETTINGS).putExtra(Settings.EXTRA_APP_PACKAGE, context.packageName),
    Intent(Settings.ACTION_APPLICATION_DETAILS_SETTINGS, Uri.parse("package:${context.packageName}")),
).any { runCatching { context.startActivity(it) }.isSuccess }

@Composable
fun IslandHelpSheet(onDismiss: () -> Unit, onUnavailable: () -> Unit) {
    val context = LocalContext.current
    val c = CloudyTheme.colors
    CloudySheet(onDismiss = onDismiss) {
        Column(
            Modifier.fillMaxWidth().verticalScroll(rememberScrollState()).padding(start = 24.dp, end = 24.dp, bottom = 16.dp),
            verticalArrangement = Arrangement.spacedBy(12.dp),
        ) {
            Text("悬浮岛没出现？", modifier = Modifier.semantics { heading() }, fontSize = CloudyType.DialogTitle, color = c.inkPrimary)
            islandSteps.forEachIndexed { index, step ->
                Row(Modifier.semantics(mergeDescendants = true) {}, horizontalArrangement = Arrangement.spacedBy(12.dp)) {
                    Box(Modifier.sizeIn(minWidth = 24.dp, minHeight = 24.dp).clip(CircleShape).background(c.segTrack), Alignment.Center) {
                        Text("${index + 1}", style = LocalTextStyle.current.copy(fontFeatureSettings = "tnum"), fontSize = CloudyType.Secondary, color = c.inkPrimary)
                    }
                    Text(step, fontSize = CloudyType.Value, color = c.inkPrimary, modifier = Modifier.weight(1f))
                }
            }
            Text(
                "悬浮岛由系统绘制，应用只能发送标准的播放通知。不同系统版本的开关位置和名称可能不同。",
                fontSize = CloudyType.Secondary,
                color = c.inkMuted,
            )
            CloudyPrimaryButton(
                "通知设置",
                onClick = { if (!openNotificationSettings(context)) onUnavailable() },
                modifier = Modifier.fillMaxWidth(),
            )
        }
    }
}
