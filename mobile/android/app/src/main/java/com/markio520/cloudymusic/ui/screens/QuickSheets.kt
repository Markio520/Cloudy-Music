package com.markio520.cloudymusic.ui.screens

import android.appwidget.AppWidgetManager
import android.appwidget.AppWidgetProvider
import android.content.ComponentName
import android.content.Context
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.unit.dp
import com.markio520.cloudymusic.playback.SleepTimerState
import com.markio520.cloudymusic.ui.components.CloudyIcons
import com.markio520.cloudymusic.ui.components.CloudyMenuItem
import com.markio520.cloudymusic.ui.components.CloudyMenuSheet
import com.markio520.cloudymusic.ui.components.CloudySheet
import com.markio520.cloudymusic.ui.player.SleepTimerPanelContent
import com.markio520.cloudymusic.widget.LargeCloudyWidgetProvider
import com.markio520.cloudymusic.widget.MediumCloudyWidgetProvider
import com.markio520.cloudymusic.widget.SmallCloudyWidgetProvider

// The sheets 设置 opens for things that otherwise live in the player or on the home screen.

@Composable
private fun SettingsSheet(onDismiss: () -> Unit, content: @Composable () -> Unit) {
    CloudySheet(onDismiss = onDismiss) {
        Column(
            modifier = Modifier.fillMaxWidth().verticalScroll(rememberScrollState())
                .padding(start = 20.dp, end = 20.dp, top = 6.dp, bottom = 16.dp),
            verticalArrangement = Arrangement.spacedBy(12.dp),
        ) { content() }
    }
}

@Composable
fun SleepTimerSheet(
    state: SleepTimerState,
    onDismiss: () -> Unit,
    onStartMinutes: (Int, Boolean) -> Unit,
    onStartAfterCurrent: (Boolean) -> Unit,
    onStartAfterTracks: (Int, Boolean) -> Unit,
    onToggleFade: (Boolean) -> Unit,
    onExtend: () -> Unit,
    onCancel: () -> Unit,
) = SettingsSheet(onDismiss) {
    SleepTimerPanelContent(
        state = state,
        onBack = onDismiss,
        onStartMinutes = onStartMinutes,
        onStartAfterCurrent = onStartAfterCurrent,
        onStartAfterTracks = onStartAfterTracks,
        onToggleFade = onToggleFade,
        onExtend = onExtend,
        onCancel = onCancel,
    )
}

/** The three desktop widgets and the label of each in the picker. */
internal val widgetChoices: List<Pair<String, Class<out AppWidgetProvider>>> = listOf(
    "小 · 2×1" to SmallCloudyWidgetProvider::class.java,
    "中 · 4×1" to MediumCloudyWidgetProvider::class.java,
    "大 · 4×2" to LargeCloudyWidgetProvider::class.java,
)

/** Asks the launcher to place the widget. False when the launcher cannot do that. */
internal fun requestPinWidget(context: Context, provider: Class<out AppWidgetProvider>): Boolean {
    val manager = AppWidgetManager.getInstance(context) ?: return false
    return manager.isRequestPinAppWidgetSupported &&
        runCatching { manager.requestPinAppWidget(ComponentName(context, provider), null, null) }.getOrDefault(false)
}

@Composable
fun WidgetPickerSheet(onDismiss: () -> Unit, onUnsupported: () -> Unit) {
    val context = LocalContext.current
    CloudyMenuSheet(expanded = true, onDismissRequest = onDismiss) {
        widgetChoices.forEach { (label, provider) ->
            CloudyMenuItem(label, CloudyIcons.Grid, onClick = {
                if (!requestPinWidget(context, provider)) onUnsupported()
                onDismiss()
            })
        }
    }
}
