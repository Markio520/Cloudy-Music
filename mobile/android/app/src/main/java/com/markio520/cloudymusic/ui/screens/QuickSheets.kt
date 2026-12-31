package com.markio520.cloudymusic.ui.screens

import androidx.compose.material3.Text
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.size
import androidx.compose.ui.Alignment
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.foundation.Image
import androidx.compose.ui.res.painterResource
import com.markio520.cloudymusic.R
import com.markio520.cloudymusic.ui.theme.CloudyTheme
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
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import kotlinx.coroutines.flow.StateFlow
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.unit.dp
import com.markio520.cloudymusic.playback.SleepTimerState
import com.markio520.cloudymusic.ui.components.CloudySheet
import com.markio520.cloudymusic.ui.components.SheetCard
import com.markio520.cloudymusic.ui.theme.CloudyType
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
    state: SleepTimerState = SleepTimerState(),
    onDismiss: () -> Unit,
    onStartMinutes: (Int, Boolean) -> Unit,
    onStartAfterCurrent: (Boolean) -> Unit,
    onStartAfterTracks: (Int, Boolean) -> Unit,
    onToggleFade: (Boolean) -> Unit,
    onExtend: () -> Unit,
    onCancel: () -> Unit,
    stateFlow: StateFlow<SleepTimerState>? = null,
) = SettingsSheet(onDismiss) {
    val current = stateFlow?.collectAsStateWithLifecycle()?.value ?: state
    SleepTimerPanelContent(
        state = current,
        onBack = onDismiss,
        onStartMinutes = onStartMinutes,
        onStartAfterCurrent = onStartAfterCurrent,
        onStartAfterTracks = onStartAfterTracks,
        onToggleFade = onToggleFade,
        onExtend = onExtend,
        onCancel = onCancel,
        showBack = false,
    )
}

/** The three desktop widgets and the label of each in the picker. */
internal val widgetChoices: List<Pair<String, Class<out AppWidgetProvider>>> = listOf(
    "小 · 2×1" to SmallCloudyWidgetProvider::class.java,
    "中 · 4×1" to MediumCloudyWidgetProvider::class.java,
    "大 · 4×2" to LargeCloudyWidgetProvider::class.java,
)

private val widgetPreviews = listOf(
    R.drawable.widget_preview_small, R.drawable.widget_preview_medium, R.drawable.widget_preview_large,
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
    CloudySheet(onDismiss = onDismiss) {
        val c = CloudyTheme.colors
        Column(Modifier.fillMaxWidth().verticalScroll(rememberScrollState()).padding(horizontal = 16.dp, vertical = 10.dp)) {
            Text("添加桌面小组件", Modifier.padding(start = 4.dp, bottom = 12.dp), fontSize = CloudyType.DialogTitle, fontWeight = FontWeight.Bold, color = c.inkPrimary)
            SheetCard(widgetChoices.mapIndexed { index, (label, provider) ->
                {
                    Row(
                        Modifier.fillMaxWidth()
                            .clickable {
                                if (!requestPinWidget(context, provider)) onUnsupported()
                                onDismiss()
                            }.padding(horizontal = 16.dp, vertical = 12.dp),
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        Box(Modifier.width(114.dp), contentAlignment = Alignment.CenterStart) {
                            Image(
                                painter = painterResource(widgetPreviews[index]),
                                contentDescription = null,
                                modifier = Modifier.size(if (index == 0) 70.dp else 100.dp, 46.dp),
                            )
                        }
                        Text(label, fontSize = CloudyType.Body, color = c.inkPrimary, modifier = Modifier.weight(1f))
                        Text("添加", fontSize = CloudyType.Control, fontWeight = FontWeight.SemiBold, color = c.accentInk)
                    }
                }
            })
        }
    }
}
