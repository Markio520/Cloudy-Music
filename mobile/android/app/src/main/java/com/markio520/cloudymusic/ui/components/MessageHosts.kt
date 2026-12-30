package com.markio520.cloudymusic.ui.components

import androidx.compose.foundation.border
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.ui.Alignment
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.SnackbarData
import androidx.compose.material3.SnackbarDuration
import androidx.compose.material3.SnackbarVisuals
import androidx.compose.material3.SnackbarHost
import androidx.compose.material3.SnackbarHostState
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.mutableStateListOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.staticCompositionLocalOf
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.semantics.LiveRegionMode
import androidx.compose.ui.semantics.liveRegion
import androidx.compose.ui.semantics.semantics
import com.markio520.cloudymusic.ui.theme.CloudyCorners
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.unit.IntOffset
import androidx.compose.ui.unit.IntRect
import androidx.compose.ui.unit.IntSize
import androidx.compose.ui.unit.LayoutDirection
import androidx.compose.ui.unit.dp
import androidx.compose.ui.window.Popup
import androidx.compose.ui.window.PopupPositionProvider
import com.markio520.cloudymusic.ui.theme.CloudyTheme

/**
 * Where short messages are drawn. A bottom sheet is a window of its own above the page, so every open
 * [CloudySheet] registers here and only the topmost one shows the message; without a sheet the page does.
 */
class MessageHosts(
    val snackbar: SnackbarHostState = SnackbarHostState(),
) {
    private val sheets = mutableStateListOf<Any>()

    fun enter(sheet: Any) {
        if (sheet !in sheets) sheets.add(sheet)
    }

    fun leave(sheet: Any) {
        sheets.remove(sheet)
    }

    /** [sheet] is null for the page itself. */
    fun isTop(sheet: Any?): Boolean = sheets.lastOrNull() === sheet
}

/** Keep the artist action with the displayed notice, even if a later song has the same title. */
internal class ActionNotice(
    override val message: String,
    override val actionLabel: String?,
    val secondAction: Pair<String, () -> Unit>?,
) : SnackbarVisuals {
    override val duration = SnackbarDuration.Short
    override val withDismissAction = false
}

val LocalMessageHosts = staticCompositionLocalOf<MessageHosts?> { null }

/** The page's own message host; stays quiet while a sheet covers the page. */
@Composable
fun PageMessages(hosts: MessageHosts, modifier: Modifier = Modifier) {
    if (hosts.isTop(null)) SnackbarHost(hosts.snackbar, modifier) { CloudyMessage(it) }
}

/** Floats the current message just above the sheet it is placed in, so it never covers the sheet's buttons. */
@Composable
internal fun SheetMessages() {
    val hosts = LocalMessageHosts.current ?: return
    val me = remember { Any() }
    DisposableEffect(hosts) {
        hosts.enter(me)
        onDispose { hosts.leave(me) }
    }
    if (!hosts.isTop(me) || hosts.snackbar.currentSnackbarData == null) return
    val gap = with(LocalDensity.current) { 12.dp.roundToPx() }
    val above = remember(gap) {
        object : PopupPositionProvider {
            override fun calculatePosition(
                anchorBounds: IntRect,
                windowSize: IntSize,
                layoutDirection: LayoutDirection,
                popupContentSize: IntSize,
            ) = messageOffset(anchorBounds.top, windowSize.width, popupContentSize, gap)
        }
    }
    Popup(popupPositionProvider = above) {
        SnackbarHost(hosts.snackbar, Modifier.padding(horizontal = 24.dp)) { CloudyMessage(it) }
    }
}

/** Centred, [gap] above the sheet; a sheet reaching the top of the screen gets the message on its top edge. */
internal fun messageOffset(sheetTop: Int, windowWidth: Int, message: IntSize, gap: Int): IntOffset =
    IntOffset((windowWidth - message.width) / 2, (sheetTop - gap - message.height).coerceAtLeast(gap))

/** One capsule for every message, with or without actions; it follows the light or dark theme. */
@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun CloudyMessage(data: SnackbarData) {
    val c = CloudyTheme.colors
    val label = data.visuals.actionLabel
    val second = (data.visuals as? ActionNotice)?.secondAction
    val shape = if (second != null) RoundedCornerShape(CloudyCorners.Dialog) else CircleShape
    Surface(
        shape = shape,
        color = c.surfaceElevated,
        shadowElevation = 12.dp,
        modifier = Modifier
            .padding(horizontal = if (label != null) 12.dp else 0.dp, vertical = if (label != null) 6.dp else 0.dp)
            .border(1.dp, c.hairline, shape)
            .semantics { liveRegion = LiveRegionMode.Polite },
    ) {
        val text: @Composable (Modifier) -> Unit = {
            Text(
                text = data.visuals.message,
                style = MaterialTheme.typography.bodyMedium,
                color = c.inkPrimary,
                modifier = it,
            )
        }
        val action: @Composable (String, () -> Unit) -> Unit = { name, run ->
            TextButton(onClick = run, modifier = Modifier.heightIn(min = 48.dp)) {
                Text(name, color = c.accentInk, fontWeight = FontWeight.SemiBold)
            }
        }
        when {
            // Two actions take their own line.
            second != null -> Column(Modifier.fillMaxWidth().padding(start = 20.dp, end = 8.dp, top = 12.dp)) {
                text(Modifier.padding(end = 12.dp))
                FlowRow(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.End) {
                    action(second.first) { second.second(); data.dismiss() }
                    action(label.orEmpty(), data::performAction)
                }
            }
            label != null -> Row(
                Modifier.fillMaxWidth().heightIn(min = 52.dp).padding(start = 20.dp, end = 8.dp),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                text(Modifier.weight(1f).padding(vertical = 8.dp))
                action(label, data::performAction)
            }
            else -> text(Modifier.padding(horizontal = 18.dp, vertical = 10.dp))
        }
    }
}
