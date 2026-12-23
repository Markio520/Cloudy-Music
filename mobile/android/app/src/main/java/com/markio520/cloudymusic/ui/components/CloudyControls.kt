package com.markio520.cloudymusic.ui.components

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
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ColumnScope
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.BasicTextField
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.rounded.PlaylistAdd
import androidx.compose.material.icons.automirrored.rounded.QueueMusic
import androidx.compose.material.icons.rounded.DeleteOutline
import androidx.compose.material.icons.rounded.Favorite
import androidx.compose.material.icons.rounded.FavoriteBorder
import androidx.compose.material.icons.rounded.PlayArrow
import androidx.compose.material3.DropdownMenu
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.ModalBottomSheet
import androidx.compose.material3.Surface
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
import androidx.compose.ui.draw.shadow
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
import androidx.compose.ui.unit.DpOffset
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.compose.ui.window.Dialog
import androidx.compose.ui.window.DialogProperties
import com.markio520.cloudymusic.model.TrackItem
import com.markio520.cloudymusic.ui.theme.CloudyType
import androidx.compose.ui.graphics.lerp
import androidx.compose.ui.layout.layout
import com.markio520.cloudymusic.ui.theme.CloudyCorners
import com.markio520.cloudymusic.ui.theme.CloudyTheme
import androidx.compose.ui.platform.LocalView
import androidx.compose.ui.window.DialogWindowProvider
import androidx.compose.runtime.SideEffect
import com.markio520.cloudymusic.ui.theme.CloudyColors
import com.markio520.cloudymusic.ui.theme.buildCloudyColors

/**
 * Refined desktop-aligned popover menu (`20dp` corner, subtle border, icon-aligned compact rows).
 */
@Composable
fun CloudyDropdownMenu(
    expanded: Boolean,
    onDismissRequest: () -> Unit,
    offset: DpOffset = DpOffset(0.dp, 6.dp),
    content: @Composable ColumnScope.() -> Unit,
) {
    val c = CloudyTheme.colors
    DropdownMenu(
        expanded = expanded,
        onDismissRequest = onDismissRequest,
        offset = offset,
        shape = RoundedCornerShape(CloudyCorners.Pane),
        containerColor = if (c.isDark) Color(0xF5222228) else Color(0xFAFFFFFF),
        tonalElevation = 0.dp,
        shadowElevation = 14.dp,
        border = androidx.compose.foundation.BorderStroke(1.dp, c.hairline),
        modifier = Modifier.widthIn(min = 168.dp, max = 236.dp),
    ) {
        Column(
            modifier = Modifier.padding(horizontal = 6.dp, vertical = 2.dp),
            verticalArrangement = Arrangement.spacedBy(2.dp),
            content = content,
        )
    }
}

@Composable
fun CloudyMenuItem(
    label: String,
    icon: ImageVector,
    onClick: () -> Unit,
    isDanger: Boolean = false,
    selected: Boolean = false,
    enabled: Boolean = true,
) {
    val c = CloudyTheme.colors
    val tint = when {
        !enabled -> c.inkMuted
        isDanger -> c.danger
        selected -> c.accent
        else -> c.inkPrimary
    }
    Row(
        modifier = Modifier
            .fillMaxWidth()
            .clip(RoundedCornerShape(12.dp))
            .background(if (selected) c.accentSoft else Color.Transparent)
            .clickable(enabled = enabled, onClick = onClick)
            .padding(horizontal = 12.dp, vertical = 10.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Icon(
            imageVector = icon,
            contentDescription = null,
            tint = if (isDanger) c.danger else if (selected) c.accent else c.inkSecondary,
            modifier = Modifier.size(17.dp),
        )
        Spacer(Modifier.width(10.dp))
        Text(
            text = label,
            fontSize = CloudyType.Value,
            fontWeight = if (selected) FontWeight.SemiBold else FontWeight.Medium,
            color = tint,
            maxLines = 1,
            overflow = TextOverflow.Ellipsis,
        )
    }
}

@Composable
fun CloudyMenuDivider() {
    val c = CloudyTheme.colors
    HorizontalDivider(
        modifier = Modifier.padding(horizontal = 10.dp, vertical = 4.dp),
        thickness = 0.75.dp,
        color = c.hairline,
    )
}

/**
 * Final-design bottom sheet frame (mock 27/29, 08c/08d): floats 8dp from the screen edges, 26dp
 * corners on all sides, `.glass` surface (blurred screen behind, tint, 0.5dp edge, soft shadow)
 * over a [scrim], and a 36×4 handle. [panel] overrides the glass recipe (player panels are light and
 * near-opaque whatever the theme, see [lightPanelColors]).
 */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun CloudyGlassSheet(
    onDismiss: () -> Unit,
    scrim: Color = Color.Black.copy(alpha = 0.32f),
    panel: GlassStyle? = null,
    content: @Composable ColumnScope.() -> Unit,
) {
    val c = CloudyTheme.colors
    val shape = RoundedCornerShape(CloudyCorners.Dialog)
    val style = (panel ?: GlassStyles.pane(c)).copy(scrim = scrim)
    val source = LocalSheetBackdrop.current
    ModalBottomSheet(
        onDismissRequest = onDismiss,
        sheetState = rememberModalBottomSheetState(skipPartiallyExpanded = true),
        shape = shape,
        containerColor = Color.Transparent,
        contentColor = c.inkPrimary,
        tonalElevation = 0.dp,
        scrimColor = scrim,
        dragHandle = null,
    ) {
        Column(
            modifier = Modifier
                .fillMaxWidth()
                .navigationBarsPadding()
                .padding(start = 8.dp, end = 8.dp, bottom = 8.dp)
                .glass(shape, style, source)
                .clip(shape),
        ) {
            Box(
                modifier = Modifier
                    .align(Alignment.CenterHorizontally)
                    .padding(top = 8.dp)
                    .width(36.dp)
                    .height(4.dp)
                    .clip(CircleShape)
                    .background(c.inkMuted.copy(alpha = 0.6f)),
            )
            content()
        }
    }
}

/** Light ink/surfaces for panels the design always draws light (08c / 08d over the dark player). */
@Composable
fun lightPanelColors(c: CloudyColors = CloudyTheme.colors): CloudyColors = if (!c.isDark) c else {
    remember(c) {
        buildCloudyColors(isDark = false, material = c.material).copy(
            accent = c.accent,
            accentBright = c.accentBright,
            accentSoft = c.accent.copy(alpha = 0.10f),
            accentGlow = c.accent.copy(alpha = 0.24f),
            sqBorder = c.accent.copy(alpha = 0.36f),
            accentOnSolid = c.accentOnSolid,
            heart = c.accent,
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
        Column(Modifier.weight(1f)) {
            Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                Text(
                    text = track.title,
                    modifier = Modifier.weight(1f, fill = false),
                    fontSize = CloudyType.Section,
                    fontWeight = FontWeight.Bold,
                    color = c.inkPrimary,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                )
                QualityBadge(label = track.qualityBadge)
            }
            Text(
                text = listOfNotNull(
                    track.artist.takeIf { it.isNotBlank() },
                    track.album.takeIf { it.isNotBlank() },
                    track.durationMs.takeIf { it > 0 }?.let { formatDuration(it) },
                ).joinToString(" · "),
                style = MaterialTheme.typography.bodyMedium,
                color = c.inkSecondary,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
            )
        }
        if (onToggleFavorite != null) {
            PlainIconButton(
                icon = if (isFavorite) CloudyIcons.HeartFilled else CloudyIcons.Heart,
                contentDescription = if (isFavorite) "取消喜欢" else "喜欢",
                onClick = onToggleFavorite,
                tint = if (isFavorite) c.accent else c.inkSecondary,
                modifier = Modifier.heartBounce(isFavorite),
            )
        }
    }
}

/** Hairline between action groups, with 8dp of air on both sides (mock 27). */
@Composable
fun SheetGroupDivider(first: Boolean = false) {
    val c = CloudyTheme.colors
    if (!first) Spacer(Modifier.height(8.dp))
    HorizontalDivider(modifier = Modifier.padding(horizontal = 20.dp), thickness = 0.5.dp, color = c.hairline)
    Spacer(Modifier.height(8.dp))
}

/** 48dp action row: 22dp muted line icon, 16dp gap, 15sp label. Danger rows are red. */
@Composable
fun SheetActionRow(
    icon: ImageVector,
    label: String,
    onClick: () -> Unit,
    danger: Boolean = false,
    tint: Color? = null,
) {
    val c = CloudyTheme.colors
    val fg = when {
        danger -> c.danger
        tint != null -> tint
        else -> c.inkPrimary
    }
    Row(
        modifier = Modifier
            .fillMaxWidth()
            .height(48.dp)
            .clickable(onClick = onClick)
            .padding(horizontal = 24.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(16.dp),
    ) {
        Icon(icon, contentDescription = null, tint = if (danger) c.danger else tint ?: c.inkSecondary, modifier = Modifier.size(22.dp))
        Text(
            text = label,
            fontSize = CloudyType.Body,
            color = fg,
            maxLines = 1,
            overflow = TextOverflow.Ellipsis,
        )
    }
}

/**
 * Compact track `...` sheet used by the shared track rows (same frame and rows as mock 27).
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
    CloudyGlassSheet(onDismiss = onDismiss) {
        SheetTrackHeader(
            track = track,
            isFavorite = isFavorite,
            onToggleFavorite = onToggleFavorite?.let { toggle -> { onDismiss(); toggle() } },
        )
        SheetGroupDivider(first = true)
        if (onPlayNow != null) {
            SheetActionRow(CloudyIcons.Play, "立即播放", onClick = { onDismiss(); onPlayNow() })
        }
        if (onPlayNext != null) {
            SheetActionRow(CloudyIcons.PlayNext, "下一首播放", onClick = { onDismiss(); onPlayNext() })
        }
        if (onAddToPlaylist != null) {
            SheetActionRow(CloudyIcons.PlaylistAdd, "添加到歌单…", onClick = { onDismiss(); onAddToPlaylist() })
        }
        if (onRemove != null) {
            SheetGroupDivider()
            SheetActionRow(CloudyIcons.Trash, "从当前列表移除", danger = true, onClick = { onDismiss(); onRemove() })
        }
        Spacer(Modifier.height(16.dp))
    }
}

/**
 * Confirmation dialog (mock 28): glass card 36dp from the screen edges, 26dp corners, 18sp title,
 * 12.5sp explanation of the impact, 36dp capsule buttons (plain cancel + accent or red confirm).
 */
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
    content: @Composable ColumnScope.() -> Unit,
) {
    val c = CloudyTheme.colors
    val shape = RoundedCornerShape(CloudyCorners.Dialog)
    Dialog(
        onDismissRequest = onDismissRequest,
        properties = DialogProperties(usePlatformDefaultWidth = false),
    ) {
        // `.glass.dlg` over a 32% scrim: blurred screen, 90% tint, 0.5dp edge, 0 18 44 -12 shadow.
        val window = (LocalView.current.parent as? DialogWindowProvider)?.window
        SideEffect { window?.setDimAmount(0.32f) }
        val source = LocalSheetBackdrop.current
        Surface(
            modifier = Modifier
                .fillMaxWidth()
                .padding(horizontal = 36.dp)
                .dialogEnter()
                .glass(shape, GlassStyles.dialog(c).copy(scrim = Color.Black.copy(alpha = 0.32f)), source)
                .clip(shape),
            color = Color.Transparent,
        ) {
            Column(modifier = Modifier.padding(start = 24.dp, end = 24.dp, top = 24.dp, bottom = 20.dp)) {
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
                // Extra content gets 12dp of air only when it actually draws something.
                Column(
                    Modifier.layout { measurable, constraints ->
                        val placeable = measurable.measure(constraints)
                        val top = if (placeable.height > 0) 12.dp.roundToPx() else 0
                        layout(placeable.width, placeable.height + top) { placeable.place(0, top) }
                    },
                    content = content,
                )
                Spacer(Modifier.height(22.dp))
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.End,
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    if (dismissLabel != null) {
                        CloudySecondaryButton(
                            label = dismissLabel,
                            onClick = onDismissRequest,
                        )
                        Spacer(Modifier.width(10.dp))
                    }
                    CloudyPrimaryButton(
                        label = confirmLabel,
                        onClick = onConfirm,
                        enabled = confirmEnabled,
                        isDanger = isDanger,
                    )
                }
            }
        }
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
            .height(48.dp)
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
                modifier = Modifier
                    .fillMaxWidth()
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
        isDanger -> c.danger
        else -> c.accent
    }
    val fg = when {
        !enabled -> c.inkMuted
        isDanger -> Color.White
        else -> c.accentOnSolid
    }
    Row(
        modifier = modifier
            .pressScale(enabled)
            .height(if (compact) 32.dp else 36.dp)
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
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
    icon: ImageVector? = null,
    enabled: Boolean = true,
    isDanger: Boolean = false,
) {
    val c = CloudyTheme.colors
    val fg = when {
        !enabled -> c.inkMuted
        isDanger -> c.danger
        else -> c.inkPrimary
    }
    Row(
        modifier = modifier
            .pressScale(enabled)
            .height(36.dp)
            .clip(CircleShape)
            .background(if (isDanger) c.dangerSoft else if (c.isDark) Color(0x14FFFFFF) else Color(0x0E000000))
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
            fontSize = CloudyType.Value,
            fontWeight = FontWeight.SemiBold,
            color = fg,
            maxLines = 1,
        )
    }
}

/**
 * Capsule toggle switch (mock `.switch`: 44×26dp, 22dp knob, accent mixed with 18% grey when on).
 */
@Composable
fun CloudySwitch(
    checked: Boolean,
    onCheckedChange: (Boolean) -> Unit,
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
            .background(trackColor)
            .clickable(
                interactionSource = remember { MutableInteractionSource() },
                indication = null,
                onClick = { onCheckedChange(!checked) },
            )
            .padding(2.dp),
        contentAlignment = Alignment.CenterStart,
    ) {
        Box(
            modifier = Modifier
                .offset(x = knobOffset)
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
    value: Float,
    onValueChange: (Float) -> Unit,
    onValueChangeFinished: () -> Unit,
    modifier: Modifier = Modifier,
    activeColor: Color = Color.White.copy(alpha = 0.94f),
    inactiveColor: Color = Color.White.copy(alpha = 0.22f),
) {
    var isDragging by remember { mutableStateOf(false) }
    val thumbRadius by animateDpAsState(
        targetValue = if (isDragging) 6.5.dp else 4.5.dp,
        animationSpec = spring(stiffness = Spring.StiffnessMediumLow),
        label = "scrubThumb",
    )
    val clamped = value.coerceIn(0f, 1f)

    Canvas(
        modifier = modifier
            .height(26.dp)
            .pointerInput(Unit) {
                detectTapGestures { offset ->
                    val frac = (offset.x / size.width.coerceAtLeast(1)).coerceIn(0f, 1f)
                    onValueChange(frac)
                    onValueChangeFinished()
                }
            }
            .pointerInput(Unit) {
                detectHorizontalDragGestures(
                    onDragStart = { offset ->
                        isDragging = true
                        val frac = (offset.x / size.width.coerceAtLeast(1)).coerceIn(0f, 1f)
                        onValueChange(frac)
                    },
                    onDragEnd = {
                        isDragging = false
                        onValueChangeFinished()
                    },
                    onDragCancel = {
                        isDragging = false
                        onValueChangeFinished()
                    },
                    onHorizontalDrag = { change, _ ->
                        change.consume()
                        val frac = (change.position.x / size.width.coerceAtLeast(1)).coerceIn(0f, 1f)
                        onValueChange(frac)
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
        val activeX = startX + trackW * clamped

        // Inactive track
        drawRoundRect(
            color = inactiveColor,
            topLeft = Offset(startX, cy - trackH / 2f),
            size = Size(trackW, trackH),
            cornerRadius = CornerRadius(trackH / 2f, trackH / 2f),
        )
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
