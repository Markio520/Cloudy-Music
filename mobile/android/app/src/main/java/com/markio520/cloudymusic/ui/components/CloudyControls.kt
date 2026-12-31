package com.markio520.cloudymusic.ui.components

import androidx.compose.foundation.layout.sizeIn
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.AnnotatedString
import androidx.compose.material3.LocalTextStyle
import androidx.activity.compose.BackHandler
import androidx.compose.foundation.selection.toggleable
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.ui.semantics.ProgressBarRangeInfo
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.progressBarRangeInfo
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.semantics.setProgress
import androidx.compose.ui.semantics.stateDescription
import androidx.compose.ui.unit.offset
import androidx.compose.ui.unit.IntOffset
import androidx.compose.ui.draw.drawBehind
import androidx.compose.ui.graphics.compositeOver
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.material3.SheetValue
import androidx.compose.foundation.verticalScroll
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.widthIn
import androidx.compose.ui.window.Dialog
import androidx.compose.ui.window.DialogProperties
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.heightIn
import androidx.compose.animation.animateColorAsState
import androidx.compose.animation.core.Spring
import androidx.compose.animation.core.animateDpAsState
import androidx.compose.animation.core.spring
import androidx.compose.animation.core.tween
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.gestures.detectHorizontalDragGestures
import androidx.compose.foundation.gestures.detectTapGestures
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ColumnScope
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.RowScope
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.BasicTextField
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.ModalBottomSheet
import androidx.compose.material3.ModalBottomSheetProperties
import androidx.compose.material3.Text
import androidx.compose.material3.rememberModalBottomSheetState
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.focus.onFocusChanged
import androidx.compose.ui.geometry.CornerRadius
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.SolidColor
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.VisualTransformation
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.markio520.cloudymusic.model.TrackItem
import com.markio520.cloudymusic.ui.theme.CloudyType
import androidx.compose.ui.graphics.lerp
import androidx.compose.ui.layout.layout
import androidx.compose.ui.layout.Layout
import androidx.compose.ui.layout.Measured
import androidx.compose.ui.layout.Placeable
import androidx.compose.ui.layout.VerticalAlignmentLine
import androidx.compose.ui.layout.layoutId
import androidx.compose.ui.draw.drawWithContent
import androidx.compose.ui.graphics.RectangleShape
import androidx.compose.ui.graphics.Shape
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.unit.IntRect
import com.markio520.cloudymusic.ui.theme.CloudyCorners
import com.markio520.cloudymusic.ui.theme.CloudyTheme
import com.markio520.cloudymusic.ui.theme.inkOnAccent
import androidx.compose.ui.hapticfeedback.HapticFeedbackType
import androidx.compose.ui.platform.LocalHapticFeedback
import androidx.compose.ui.platform.LocalView
import androidx.compose.ui.semantics.selected
import androidx.compose.ui.window.DialogWindowProvider
import androidx.compose.runtime.SideEffect
import com.markio520.cloudymusic.ui.theme.applySheetBars
import androidx.compose.runtime.derivedStateOf
import kotlin.math.roundToInt
import com.markio520.cloudymusic.ui.theme.CloudyColors
import com.markio520.cloudymusic.ui.theme.buildCloudyColors
import kotlinx.coroutines.launch

/**
 * Menu as a [CloudySheet] of [CloudyMenuItem] rows; every former popover menu uses this. Neighbouring rows
 * share one card; [CloudyMenuDivider] starts the next card, and so does the first dangerous row.
 */
@Composable
fun CloudyMenuSheet(
    expanded: Boolean,
    onDismissRequest: () -> Unit,
    title: String = "更多操作",
    /** Replaces the plain [title] text, e.g. a playlist's cover + name. */
    header: (@Composable () -> Unit)? = null,
    /** An optional line under the title. */
    subtitle: String? = null,
    /** Raise for a long menu that should still fit a phone screen without scrolling. */
    maxHeight: androidx.compose.ui.unit.Dp = 580.dp,
    content: @Composable ColumnScope.() -> Unit,
) {
    if (!expanded) return
    CloudySheet(onDismiss = onDismissRequest, maxHeight = maxHeight) {
        Column(Modifier.fillMaxWidth().verticalScroll(rememberScrollState()).padding(horizontal = 16.dp, vertical = 10.dp)) {
            if (header != null) {
                Box(Modifier.padding(start = 4.dp, bottom = 12.dp)) { header() }
            } else {
                Column(Modifier.padding(start = 4.dp, bottom = 12.dp)) {
                    Text(title, fontSize = CloudyType.DialogTitle, fontWeight = FontWeight.Bold, color = CloudyTheme.colors.inkPrimary)
                    if (!subtitle.isNullOrBlank()) {
                        Text(subtitle, Modifier.padding(top = 2.dp), style = MaterialTheme.typography.bodyMedium, color = CloudyTheme.colors.inkSecondary)
                    }
                }
            }
            MenuCards(content)
        }
    }
}

/** How a child of [MenuCards] takes part in grouping. Anything else stands alone outside the cards. */
private enum class MenuSlot { ROW, DANGER, BREAK }

private class MenuRows(val rows: List<IntRect>)

/** Lays the rows out as grouped cards with hairlines between them. */
@Composable
internal fun MenuCards(content: @Composable ColumnScope.() -> Unit) {
    val c = CloudyTheme.colors
    var cards by remember { mutableStateOf(emptyList<MenuRows>()) }
    val fill = c.surfaceElevated
    val line = c.hairline
    Layout(
        content = { MenuColumnScope.content() },
        modifier = Modifier.fillMaxWidth().drawWithContent {
            val radius = CornerRadius(CloudyCorners.Card.toPx())
            cards.forEach { card ->
                val top = card.rows.first().top.toFloat()
                val height = card.rows.last().bottom - top
                drawRoundRect(fill, Offset(0f, top), Size(size.width, height), radius)
            }
            drawContent()
            cards.forEach { card ->
                val top = card.rows.first().top.toFloat()
                val height = card.rows.last().bottom - top
                drawRoundRect(line, Offset(0f, top), Size(size.width, height), radius, style = Stroke(1.dp.toPx()))
                card.rows.drop(1).forEach { row ->
                    drawLine(line, Offset(0f, row.top.toFloat()), Offset(size.width, row.top.toFloat()), 1.dp.toPx())
                }
            }
        },
    ) { measurables, constraints ->
        val gap = 12.dp.roundToPx()
        val loose = constraints.copy(minHeight = 0)
        val groups = mutableListOf<MutableList<Pair<Placeable, Boolean>>>()
        var last: MenuSlot? = null
        measurables.forEach { child ->
            val slot = child.layoutId as? MenuSlot
            if (slot == MenuSlot.BREAK) {
                last = null
                return@forEach
            }
            val placeable = child.measure(loose)
            val joins = slot != null && (last == slot || last == MenuSlot.DANGER && slot == MenuSlot.ROW)
            if (joins) groups.last().add(placeable to true) else groups.add(mutableListOf(placeable to (slot != null)))
            last = slot
        }
        var y = 0
        val placed = mutableListOf<Triple<Placeable, Int, Shape>>()
        val found = mutableListOf<MenuRows>()
        groups.forEachIndexed { index, group ->
            if (index > 0) y += gap
            val rows = mutableListOf<IntRect>()
            group.forEachIndexed { at, (placeable, row) ->
                val top = if (at == 0) CloudyCorners.Card else 0.dp
                val bottom = if (at == group.lastIndex) CloudyCorners.Card else 0.dp
                placed += Triple(placeable, y, if (row) RoundedCornerShape(top, top, bottom, bottom) else RectangleShape)
                if (row) rows += IntRect(0, y, placeable.width, y + placeable.height)
                y += placeable.height
            }
            if (rows.isNotEmpty()) found += MenuRows(rows)
        }
        if (found.map { it.rows } != cards.map { it.rows }) cards = found
        layout(constraints.maxWidth, y) {
            placed.forEach { (placeable, top, outline) ->
                placeable.placeRelativeWithLayer(0, top) {
                    shape = outline
                    clip = true
                }
            }
        }
    }
}

/** Menu content is written like a column; [MenuCards] does the placing. */
private object MenuColumnScope : ColumnScope {
    override fun Modifier.weight(weight: Float, fill: Boolean): Modifier = this
    override fun Modifier.align(alignment: Alignment.Horizontal): Modifier = this
    override fun Modifier.alignBy(alignmentLineBlock: (Measured) -> Int): Modifier = this
    override fun Modifier.alignBy(alignmentLine: VerticalAlignmentLine): Modifier = this
}

@Composable
fun CloudyMenuItem(
    label: String,
    /** Null in a plain single-choice list, where the options have no picture of their own. */
    icon: ImageVector?,
    onClick: () -> Unit,
    isDanger: Boolean = false,
    selected: Boolean = false,
    enabled: Boolean = true,
    /** The current choice, shown on the right. */
    value: String? = null,
    /** A chevron for a row that opens a further step. */
    opensMore: Boolean = false,
    /** A secondary, independently clickable bit of content at the row's end (e.g. a second action next to the main one). */
    trailing: (@Composable RowScope.() -> Unit)? = null,
    /** One of the options of a single choice: says whether it is the current one. */
    checkable: Boolean = false,
) {
    val c = CloudyTheme.colors
    val tint = when {
        !enabled -> c.inkMuted
        isDanger -> c.dangerInk
        selected -> c.accentInk
        else -> c.inkPrimary
    }
    Row(
        modifier = Modifier
            .layoutId(if (isDanger) MenuSlot.DANGER else MenuSlot.ROW)
            .fillMaxWidth()
            .background(if (selected) c.accentSoft else Color.Transparent)
            .heightIn(min = 52.dp)
            .clickable(enabled = enabled, onClick = onClick)
            .then(if (checkable) Modifier.semantics { this.selected = selected } else Modifier)
            .padding(horizontal = 16.dp, vertical = 10.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(16.dp),
    ) {
        if (icon != null) Icon(
            imageVector = icon,
            contentDescription = null,
            tint = if (!enabled) c.inkMuted else if (isDanger) c.danger else if (selected) c.accent else c.inkSecondary,
            modifier = Modifier.size(22.dp),
        )
        Text(
            text = label,
            modifier = Modifier.weight(1f),
            fontSize = CloudyType.Body,
            fontWeight = if (selected) FontWeight.SemiBold else FontWeight.Normal,
            color = tint,
            lineHeight = 21.sp,
        )
        if (value != null) Text(value, fontSize = CloudyType.Value, color = c.inkSecondary)
        if (opensMore) Icon(CloudyIcons.ChevronRight, null, tint = c.inkMuted, modifier = Modifier.size(16.dp))
        if (selected && icon != CloudyIcons.Check) Icon(CloudyIcons.Check, null, tint = tint, modifier = Modifier.size(19.dp))
        if (trailing != null) trailing()
    }
}

/** Starts the next card. */
@Composable
fun CloudyMenuDivider() {
    Spacer(Modifier.layoutId(MenuSlot.BREAK))
}

/** A card of rows with hairlines between them, for sheets (the card the menus use). */
@Composable
internal fun SheetCard(rows: List<@Composable () -> Unit>, modifier: Modifier = Modifier) {
    val c = CloudyTheme.colors
    val shape = RoundedCornerShape(CloudyCorners.Card)
    Column(modifier.fillMaxWidth().clip(shape).background(c.surfaceElevated).border(1.dp, c.hairline, shape)) {
        rows.forEachIndexed { index, row ->
            if (index > 0) HorizontalDivider(thickness = 0.75.dp, color = c.hairline)
            row()
        }
    }
}

/**
 * Action menus and lists dock to the bottom edge and stay above the keyboard.
 * The fill is the queue's card colour made opaque,
 * so the page does not show through. [canDismiss] returning false keeps the sheet up (e.g. while a form is
 * being submitted), whichever way the user tries to close it. Short messages float above the topmost sheet.
 */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun CloudySheet(
    onDismiss: () -> Unit,
    canDismiss: () -> Boolean = { true },
    /** System back asks this first and closes the sheet only on false (e.g. a sub-panel returning to its menu). */
    onBack: () -> Boolean = { false },
    maxHeight: androidx.compose.ui.unit.Dp = 580.dp,
    content: @Composable ColumnScope.() -> Unit,
) {
    val c = CloudyTheme.colors
    val dismissible by rememberUpdatedState(canDismiss)
    var closing by remember { mutableStateOf(false) }
    val dismiss by rememberUpdatedState(onDismiss)
    val sheetState = rememberModalBottomSheetState(
        skipPartiallyExpanded = true,
        confirmValueChange = { it != SheetValue.Hidden || dismissible() },
    )
    val scope = rememberCoroutineScope()
    val shape = RoundedCornerShape(topStart = CloudyCorners.Dialog, topEnd = CloudyCorners.Dialog)
    val fill = c.surface.compositeOver(c.background)
    ModalBottomSheet(
        onDismissRequest = { if (dismissible()) dismiss() },
        sheetState = sheetState,
        sheetMaxWidth = 640.dp,
        containerColor = fill,
        scrimColor = Color.Black.copy(alpha = 0.30f),
        contentColor = c.inkPrimary,
        shape = shape,
        dragHandle = null,
        // Material's own back handling closes without asking confirmValueChange, so back is always handled here.
        properties = ModalBottomSheetProperties(shouldDismissOnBackPress = false),
    ) {
        BackHandler {
            if (!closing && dismissible() && !onBack()) {
                closing = true
                scope.launch {
                    try {
                        sheetState.hide()
                        if (!sheetState.isVisible) dismiss()
                    } finally {
                        closing = false
                    }
                }
            }
        }
        val window = (LocalView.current.parent as? DialogWindowProvider)?.window
        SideEffect { window?.applySheetBars(c.isDark) }
        SheetMessages()
        Column(
            modifier = Modifier
                .fillMaxWidth()
                .navigationBarsPadding()
                .imePadding()
                .padding(top = 10.dp)
                .heightIn(max = maxHeight),
            content = content,
        )
    }
}

/** Track header of the action sheet: 48dp cover, 16sp title + badge, meta line, optional red heart. */
@Composable
fun SheetTrackHeader(
    track: TrackItem,
    isFavorite: Boolean,
    onToggleFavorite: (() -> Unit)?,
) {
    val c = CloudyTheme.colors
    Row(
        modifier = Modifier
            .fillMaxWidth()
            .padding(start = 20.dp, end = 12.dp, top = 14.dp, bottom = 14.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        CoverArt(coverUri = track.coverUri, size = 48.dp, cornerRadius = CloudyCorners.Small, seed = track.title + track.artist)
        Box(Modifier.weight(1f)) {
            val titleStyle = LocalTextStyle.current.merge(
                TextStyle(fontSize = CloudyType.Section, fontWeight = FontWeight.Bold, color = c.inkPrimary),
            )
            BadgePlacement(track.title, titleStyle, track.qualityBadge) { titleBadge, artistBadge ->
                SongTitleLine(AnnotatedString(track.title), titleStyle, titleBadge)
                ArtistLine(artistBadge) { modifier ->
                    Text(
                        // A badge moved down here takes the place of the album and the duration.
                        text = listOfNotNull(
                            track.artist.takeIf { it.isNotBlank() },
                            track.album.takeIf { artistBadge == null && it.isNotBlank() },
                            track.durationMs.takeIf { artistBadge == null && it > 0 }?.let { formatDuration(it) },
                        ).joinToString(" · "),
                        modifier = modifier,
                        style = MaterialTheme.typography.bodyMedium.copy(fontFeatureSettings = "tnum"),
                        color = c.inkSecondary,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                    )
                }
            }
        }
        if (onToggleFavorite != null) {
            PlainIconButton(
                icon = if (isFavorite) CloudyIcons.HeartFilled else CloudyIcons.Heart,
                contentDescription = if (isFavorite) "取消喜欢" else "喜欢",
                onClick = withTapFeedback(onToggleFavorite),
                tint = if (isFavorite) c.accent else c.inkSecondary,
                modifier = Modifier.heartBounce(isFavorite),
            )
        }
    }
}

/**
 * Compact track `...` sheet used by the shared track rows: the track header over the grouped cards
 * every action menu uses.
 */
@Composable
fun CloudyTrackActionSheet(
    track: TrackItem,
    isFavorite: Boolean,
    onDismiss: () -> Unit,
    onPlayNow: (() -> Unit)? = null,
    onPlayNext: (() -> Unit)? = null,
    onToggleFavorite: (() -> Unit)? = null,
    onAddToPlaylist: (() -> Unit)? = null,
    onRemove: (() -> Unit)? = null,
) {
    CloudySheet(onDismiss = onDismiss) {
        Column(Modifier.verticalScroll(rememberScrollState())) {
            SheetTrackHeader(
                track = track,
                isFavorite = isFavorite,
                onToggleFavorite = onToggleFavorite?.let { toggle -> { onDismiss(); toggle() } },
            )
            Column(Modifier.padding(start = 16.dp, end = 16.dp, bottom = 16.dp)) {
                MenuCards {
                    if (onPlayNow != null) CloudyMenuItem("立即播放", CloudyIcons.Play, onClick = { onDismiss(); onPlayNow() })
                    if (onPlayNext != null) CloudyMenuItem("下一首播放", CloudyIcons.PlayNext, onClick = { onDismiss(); onPlayNext() })
                    if (onAddToPlaylist != null) CloudyMenuItem("添加到歌单…", CloudyIcons.PlaylistAdd, onClick = { onDismiss(); onAddToPlaylist() })
                    if (onRemove != null) CloudyMenuItem("从当前列表移除", CloudyIcons.Trash, isDanger = true, onClick = { onDismiss(); onRemove() })
                }
            }
        }
    }
}

/** Title of a filter / sort sheet with its text actions on the right (重置 · 完成). */
@Composable
internal fun SheetTitleRow(title: String, onDone: () -> Unit, onReset: (() -> Unit)? = null) {
    val c = CloudyTheme.colors
    Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically) {
        Text(title, Modifier.weight(1f), fontSize = CloudyType.DialogTitle, fontWeight = FontWeight.Bold, color = c.inkPrimary)
        @Composable
        fun action(label: String, color: Color, onClick: () -> Unit) {
            Box(
                Modifier.clip(CircleShape).clickable(role = Role.Button, onClick = onClick)
                    .sizeIn(minWidth = 48.dp, minHeight = 48.dp).padding(horizontal = 8.dp),
                contentAlignment = Alignment.Center,
            ) { Text(label, fontSize = CloudyType.Action, fontWeight = FontWeight.SemiBold, color = color) }
        }
        if (onReset != null) action("重置", c.inkSecondary, onReset)
        action("完成", c.accentInk, onDone)
    }
}

/**
 * Confirmation / short form, shown in the shared [CloudySheet]: 18sp title, 12.5sp explanation of the
 * impact, capsule buttons (plain cancel + accent or red confirm). The content scrolls its own lists;
 * the buttons stay visible. Dismissing or going back calls [onDismissRequest]; [onSecondary] is the left
 * button when it means something else than closing.
 */
@OptIn(androidx.compose.foundation.layout.ExperimentalLayoutApi::class)
@Composable
fun CloudyDialog(
    title: String,
    subtitle: String? = null,
    onDismissRequest: () -> Unit,
    confirmLabel: String,
    onConfirm: () -> Unit,
    confirmEnabled: Boolean = true,
    isDanger: Boolean = false,
    dismissLabel: String? = "取消",
    canDismiss: () -> Boolean = { true },
    onBack: () -> Boolean = { false },
    onSecondary: () -> Unit = onDismissRequest,
    docked: Boolean = false,
    /** The only button stops something (取消等待…): draw it as a secondary one. */
    quietConfirm: Boolean = false,
    content: @Composable ColumnScope.() -> Unit,
) {
    val c = CloudyTheme.colors
    val body: @Composable ColumnScope.() -> Unit = {
        DialogBody(title, subtitle, confirmLabel, onConfirm, confirmEnabled, isDanger, dismissLabel, onSecondary, quietConfirm, content)
    }
    if (docked) {
        CloudySheet(onDismissRequest, canDismiss, onBack) {
            Column(Modifier.fillMaxWidth().padding(horizontal = 18.dp, vertical = 12.dp), content = body)
        }
        return
    }
    Dialog(
        onDismissRequest = { if (canDismiss()) onDismissRequest() },
        properties = DialogProperties(usePlatformDefaultWidth = false, dismissOnBackPress = false),
    ) {
        BackHandler { if (canDismiss() && !onBack()) onDismissRequest() }
        Column(
            Modifier.widthIn(max = 488.dp).fillMaxWidth().imePadding().padding(14.dp)
                .heightIn(max = 620.dp).clip(RoundedCornerShape(CloudyCorners.Dialog))
                .background(c.surface.compositeOver(c.background)).padding(20.dp),
        ) {
            SheetMessages()
            body()
        }
    }
}

@OptIn(androidx.compose.foundation.layout.ExperimentalLayoutApi::class)
@Composable
private fun ColumnScope.DialogBody(
    title: String, subtitle: String?, confirmLabel: String, onConfirm: () -> Unit,
    confirmEnabled: Boolean, isDanger: Boolean, dismissLabel: String?, onSecondary: () -> Unit,
    quietConfirm: Boolean,
    content: @Composable ColumnScope.() -> Unit,
) {
    val c = CloudyTheme.colors
    // Reserve the actions first. Very long titles and explanations can scroll independently
    // of the form, whose own lists still need a bounded viewport.
    BoxWithConstraints(Modifier.weight(1f, fill = false)) {
        val headerLimit = maxHeight * 0.6f
        Column {
            Column(Modifier.heightIn(max = headerLimit).verticalScroll(rememberScrollState())) {
                Text(
                    text = title,
                    fontSize = CloudyType.DialogTitle,
                    lineHeight = 25.sp,
                    fontWeight = FontWeight.Bold,
                    color = c.inkPrimary,
                )
                if (!subtitle.isNullOrBlank()) {
                    Spacer(Modifier.height(6.dp))
                    Text(
                        text = subtitle,
                        fontSize = CloudyType.Secondary,
                        lineHeight = 19.sp,
                        color = c.inkSecondary,
                    )
                }
            }
            // Extra content gets 12dp of air only when it actually draws something.
            Column(
                Modifier
                    .weight(1f, fill = false)
                    .layout { measurable, constraints ->
                        val gap = 12.dp.roundToPx()
                        val placeable = measurable.measure(constraints.offset(vertical = -gap))
                        val top = if (placeable.height > 0) gap else 0
                        layout(placeable.width, placeable.height + top) { placeable.place(0, top) }
                    },
                content = content,
            )
        }
    }
    // Keep the confirmation intact even when the two labels no longer fit side by side.
    Spacer(Modifier.height(16.dp))
    FlowRow(
        modifier = Modifier.fillMaxWidth(),
        horizontalArrangement = Arrangement.spacedBy(10.dp, Alignment.End),
        verticalArrangement = Arrangement.spacedBy(8.dp),
    ) {
        if (dismissLabel != null) {
            CloudySecondaryButton(
                label = dismissLabel,
                modifier = Modifier.heightIn(min = 48.dp),
                onClick = onSecondary,
            )
        }
        if (quietConfirm) CloudySecondaryButton(
            label = confirmLabel,
            modifier = Modifier.heightIn(min = 48.dp),
            onClick = onConfirm,
            enabled = confirmEnabled,
        ) else CloudyPrimaryButton(
            label = confirmLabel,
            modifier = Modifier.heightIn(min = 48.dp),
            onClick = onConfirm,
            enabled = confirmEnabled,
            isDanger = isDanger,
        )
    }
}

/**
 * Clean frosted text input field replacing chunky Material OutlinedTextField.
 */
@Composable
fun CloudyTextField(
    value: String,
    onValueChange: (String) -> Unit,
    placeholder: String,
    modifier: Modifier = Modifier,
    visualTransformation: VisualTransformation = VisualTransformation.None,
    keyboardOptions: KeyboardOptions = KeyboardOptions.Default,
    keyboardActions: KeyboardActions = KeyboardActions.Default,
    leadingIcon: ImageVector? = null,
    /** What a screen reader calls the field, when the placeholder is too short for that. */
    label: String = placeholder,
) {
    val c = CloudyTheme.colors
    var focused by remember { mutableStateOf(false) }
    val borderColor by animateColorAsState(
        targetValue = if (focused) c.accent.copy(alpha = 0.72f) else c.hairline,
        animationSpec = tween(160),
        label = "fieldBorder",
    )

    Row(
        modifier = modifier
            .fillMaxWidth()
            .heightIn(min = 48.dp)
            .clip(RoundedCornerShape(CloudyCorners.Card))
            .background(if (c.isDark) Color(0x0DFFFFFF) else Color(0xB8FFFFFF))
            .border(if (focused) 1.dp else 0.5.dp, borderColor, RoundedCornerShape(CloudyCorners.Card))
            .padding(horizontal = 16.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        if (leadingIcon != null) {
            Icon(
                imageVector = leadingIcon,
                contentDescription = null,
                tint = if (focused) c.accent else c.inkMuted,
                modifier = Modifier.size(18.dp),
            )
            Spacer(Modifier.width(8.dp))
        }
        Box(modifier = Modifier.weight(1f), contentAlignment = Alignment.CenterStart) {
            if (value.isEmpty()) {
                Text(
                    text = placeholder,
                    fontSize = CloudyType.Value,
                    color = c.inkMuted,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                )
            }
            BasicTextField(
                value = value,
                onValueChange = onValueChange,
                singleLine = true,
                textStyle = MaterialTheme.typography.bodyLarge.copy(color = c.inkPrimary),
                cursorBrush = SolidColor(c.accent),
                visualTransformation = visualTransformation,
                keyboardOptions = keyboardOptions,
                keyboardActions = keyboardActions,
                decorationBox = { editor ->
                    Box(Modifier.fillMaxWidth().heightIn(min = 48.dp), contentAlignment = Alignment.CenterStart) {
                        editor()
                    }
                },
                modifier = Modifier
                    .fillMaxWidth()
                    .semantics { if (label.isNotBlank()) contentDescription = label }
                    .onFocusChanged { focused = it.isFocused },
            )
        }
    }
}

@Composable
fun CloudyPrimaryButton(
    label: String,
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
    icon: ImageVector? = null,
    enabled: Boolean = true,
    isDanger: Boolean = false,
    /** Mock `.cap`: 36dp / 14sp; compact variant in cards is 32dp / 13sp. */
    compact: Boolean = false,
) {
    val c = CloudyTheme.colors
    val bg = when {
        !enabled -> c.segTrack
        isDanger -> c.dangerInk
        else -> c.accent
    }
    val fg = when {
        !enabled -> c.inkMuted
        isDanger -> inkOnAccent(bg)
        else -> c.accentOnSolid
    }
    Row(
        modifier = modifier
            .pressScale(enabled)
            .heightIn(min = if (compact) 32.dp else 36.dp)
            .clip(CircleShape)
            .background(bg)
            .clickable(enabled = enabled, onClick = onClick)
            .padding(horizontal = 16.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.Center,
    ) {
        if (icon != null) {
            Icon(icon, contentDescription = null, tint = fg, modifier = Modifier.size(14.dp))
            Spacer(Modifier.width(6.dp))
        }
        Text(
            text = label,
            fontSize = if (compact) CloudyType.Control else CloudyType.Value,
            fontWeight = FontWeight.SemiBold,
            color = fg,
            maxLines = 1,
        )
    }
}

@Composable
fun CloudySecondaryButton(
    label: String,
    /** Null if the whole card already handles this button's action. */
    onClick: (() -> Unit)?,
    modifier: Modifier = Modifier,
    icon: ImageVector? = null,
    enabled: Boolean = true,
    isDanger: Boolean = false,
) {
    val c = CloudyTheme.colors
    val fg = when {
        !enabled -> c.inkMuted
        isDanger -> c.dangerInk
        else -> c.inkPrimary
    }
    Row(
        modifier = modifier
            .pressScale(enabled && onClick != null)
            .heightIn(min = 36.dp)
            .clip(CircleShape)
            .background(if (isDanger) c.dangerSoft else if (c.isDark) Color(0x14FFFFFF) else Color(0x0E000000))
            .then(if (onClick == null) Modifier else Modifier.clickable(enabled = enabled, onClick = onClick))
            .padding(horizontal = 16.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.Center,
    ) {
        if (icon != null) {
            Icon(icon, contentDescription = null, tint = fg, modifier = Modifier.size(14.dp))
            Spacer(Modifier.width(6.dp))
        }
        Text(
            text = label,
            fontSize = CloudyType.Value,
            fontWeight = FontWeight.SemiBold,
            color = fg,
            maxLines = 1,
        )
    }
}

@Composable
internal fun withTapFeedback(action: () -> Unit): () -> Unit {
    val haptics = LocalHapticFeedback.current
    return {
        haptics.performHapticFeedback(HapticFeedbackType.TextHandleMove)
        action()
    }
}

@Composable
internal fun withSwitchFeedback(action: (Boolean) -> Unit): (Boolean) -> Unit {
    val haptics = LocalHapticFeedback.current
    return {
        haptics.performHapticFeedback(HapticFeedbackType.TextHandleMove)
        action(it)
    }
}

/**
 * Capsule toggle switch (mock `.switch`: 44×26dp, 22dp knob, accent mixed with 18% grey when on).
 */
@Composable
fun CloudySwitch(
    checked: Boolean,
    /** Null when a containing row already owns the toggle and its accessibility role. */
    onCheckedChange: ((Boolean) -> Unit)?,
    modifier: Modifier = Modifier,
) {
    val c = CloudyTheme.colors
    val trackColor by animateColorAsState(
        targetValue = if (checked) lerp(c.accent, Color(0xFF8A8A8A), 0.18f) else if (c.isDark) Color(0x29FFFFFF) else Color(0x14000000),
        animationSpec = tween(200),
        label = "switchTrack",
    )
    val knobOffset by animateDpAsState(
        targetValue = if (checked) 18.dp else 0.dp,
        animationSpec = spring(dampingRatio = 0.78f, stiffness = Spring.StiffnessMedium),
        label = "switchKnob",
    )

    Box(
        modifier = modifier
            .width(44.dp)
            .height(26.dp)
            .clip(CircleShape)
            .drawBehind { drawRect(trackColor) }
            .then(
                if (onCheckedChange == null) Modifier else Modifier.toggleable(
                    value = checked,
                    interactionSource = remember { MutableInteractionSource() },
                    indication = null,
                    role = Role.Switch,
                    onValueChange = withSwitchFeedback(onCheckedChange),
                ),
            )
            .padding(2.dp),
        contentAlignment = Alignment.CenterStart,
    ) {
        Box(
            modifier = Modifier
                .offset { IntOffset(knobOffset.roundToPx(), 0) }
                .size(22.dp)
                .cssShadow(CircleShape, CloudyShadows.Knob)
                .clip(CircleShape)
                .background(Color.White),
        )
    }
}

/**
 * Ultra-slim custom scrub bar for Now Playing Screen (replaces chunky Material 3 Slider).
 */
@Composable
fun CloudyScrubBar(
    /** 0..1, read while drawing: a moving position does not recompose anything. */
    value: () -> Float,
    onValueChange: (Float) -> Unit,
    onValueChangeFinished: () -> Unit,
    modifier: Modifier = Modifier,
    activeColor: Color = Color.White.copy(alpha = 0.94f),
    inactiveColor: Color = Color.White.copy(alpha = 0.22f),
    /** Spoken position, e.g. 「1:02 / 3:45」. */
    stateText: String = "",
    onValueChangeCancelled: () -> Unit = {},
    buffered: () -> Float = { 0f },
) {
    // The gesture detectors live as long as the bar: always call the current song's callbacks.
    val change by rememberUpdatedState(onValueChange)
    val finished by rememberUpdatedState(withTapFeedback(onValueChangeFinished))
    val cancelled by rememberUpdatedState(onValueChangeCancelled)
    var isDragging by remember { mutableStateOf(false) }
    val thumbRadius by animateDpAsState(
        targetValue = if (isDragging) 6.5.dp else 4.5.dp,
        animationSpec = if (LocalReduceMotion.current) tween(0) else spring(stiffness = Spring.StiffnessMediumLow),
        label = "scrubThumb",
    )
    val current by rememberUpdatedState(value)
    val spoken by remember { derivedStateOf { (current().coerceIn(0f, 1f) * 200).roundToInt() / 200f } }

    Canvas(
        modifier = modifier
            // 48dp to touch, 26dp in the layout.
            .layout { measurable, constraints ->
                val touch = 48.dp.roundToPx()
                val height = 26.dp.roundToPx()
                val placeable = measurable.measure(constraints.copy(minHeight = touch, maxHeight = touch))
                layout(placeable.width, height) { placeable.place(0, (height - touch) / 2) }
            }
            .semantics {
                contentDescription = "播放进度"
                if (stateText.isNotEmpty()) stateDescription = stateText
                progressBarRangeInfo = ProgressBarRangeInfo(spoken, 0f..1f)
                setProgress { target ->
                    change(target.coerceIn(0f, 1f))
                    finished()
                    true
                }
            }
            .pointerInput(Unit) {
                detectTapGestures { offset ->
                    val frac = (offset.x / size.width.coerceAtLeast(1)).coerceIn(0f, 1f)
                    change(frac)
                    finished()
                }
            }
            .pointerInput(Unit) {
                detectHorizontalDragGestures(
                    onDragStart = { offset ->
                        isDragging = true
                        val frac = (offset.x / size.width.coerceAtLeast(1)).coerceIn(0f, 1f)
                        change(frac)
                    },
                    onDragEnd = {
                        isDragging = false
                        finished()
                    },
                    onDragCancel = {
                        isDragging = false
                        cancelled()
                    },
                    onHorizontalDrag = { pointer, _ ->
                        pointer.consume()
                        val frac = (pointer.position.x / size.width.coerceAtLeast(1)).coerceIn(0f, 1f)
                        change(frac)
                    },
                )
            },
    ) {
        val trackH = 3.dp.toPx()
        val cy = size.height / 2f
        val r = thumbRadius.toPx()
        val startX = r
        val endX = (size.width - r).coerceAtLeast(startX + 1f)
        val trackW = endX - startX
        val activeX = startX + trackW * current().coerceIn(0f, 1f)

        // Inactive track
        drawRoundRect(
            color = inactiveColor,
            topLeft = Offset(startX, cy - trackH / 2f),
            size = Size(trackW, trackH),
            cornerRadius = CornerRadius(trackH / 2f, trackH / 2f),
        )
        val bufferedX = startX + trackW * buffered().coerceIn(0f, 1f)
        if (bufferedX > activeX) {
            drawRoundRect(
                color = activeColor.copy(alpha = 0.56f),
                topLeft = Offset(startX, cy - trackH / 2f),
                size = Size(bufferedX - startX, trackH),
                cornerRadius = CornerRadius(trackH / 2f, trackH / 2f),
            )
        }
        // Active track
        if (activeX > startX) {
            drawRoundRect(
                color = activeColor,
                topLeft = Offset(startX, cy - trackH / 2f),
                size = Size(activeX - startX, trackH),
                cornerRadius = CornerRadius(trackH / 2f, trackH / 2f),
            )
        }
        // Crisp thumb with subtle outer halo
        drawCircle(
            color = Color.White.copy(alpha = if (isDragging) 0.28f else 0.14f),
            radius = r * 1.65f,
            center = Offset(activeX, cy),
        )
        drawCircle(
            color = Color.White,
            radius = r,
            center = Offset(activeX, cy),
        )
    }
}
