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
import com.markio520.cloudymusic.ui.theme.CloudyCorners
import com.markio520.cloudymusic.ui.theme.CloudyTheme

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
            fontSize = 13.5.sp,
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
 * Flagship bottom action sheet for track `...` actions:
 * Shows cover art, song title, artist, quality badge + crisp icon action rows.
 */
@OptIn(ExperimentalMaterial3Api::class)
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
    val c = CloudyTheme.colors
    ModalBottomSheet(
        onDismissRequest = onDismiss,
        sheetState = rememberModalBottomSheetState(skipPartiallyExpanded = true),
        shape = RoundedCornerShape(topStart = CloudyCorners.Dialog, topEnd = CloudyCorners.Dialog),
        containerColor = if (c.isDark) Color(0xFF1C1C22) else Color(0xFFFFFFFF),
        contentColor = c.inkPrimary,
        dragHandle = {
            Box(
                modifier = Modifier
                    .padding(top = 10.dp, bottom = 6.dp)
                    .width(36.dp)
                    .height(4.dp)
                    .clip(CircleShape)
                    .background(c.inkMuted.copy(alpha = 0.35f)),
            )
        },
    ) {
        Column(
            modifier = Modifier
                .fillMaxWidth()
                .navigationBarsPadding()
                .padding(start = 18.dp, end = 18.dp, bottom = 18.dp),
        ) {
            // Header with cover + track info
            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(vertical = 8.dp),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                CoverArt(
                    coverUri = track.coverUri,
                    size = 48.dp,
                    cornerRadius = 12.dp,
                    seed = track.title + track.artist,
                )
                Spacer(Modifier.width(12.dp))
                Column(modifier = Modifier.weight(1f)) {
                    Text(
                        text = track.title,
                        fontSize = 15.5.sp,
                        fontWeight = FontWeight.Bold,
                        color = c.inkPrimary,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                    )
                    Spacer(Modifier.height(3.dp))
                    Row(verticalAlignment = Alignment.CenterVertically) {
                        QualityBadge(label = track.qualityBadge)
                        Spacer(Modifier.width(6.dp))
                        Text(
                            text = buildString {
                                append(track.artist)
                                if (track.album.isNotBlank()) append(" · ${track.album}")
                            },
                            style = MaterialTheme.typography.bodyMedium,
                            color = c.inkSecondary,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis,
                        )
                    }
                }
            }

            HorizontalDivider(modifier = Modifier.padding(vertical = 8.dp), color = c.hairline)

            if (onPlayNow != null) {
                SheetActionRow(
                    icon = Icons.Rounded.PlayArrow,
                    label = "立即播放",
                    onClick = {
                        onDismiss()
                        onPlayNow()
                    },
                )
            }
            if (onPlayNext != null) {
                SheetActionRow(
                    icon = Icons.AutoMirrored.Rounded.QueueMusic,
                    label = "下一首播放",
                    onClick = {
                        onDismiss()
                        onPlayNext()
                    },
                )
            }
            if (onToggleFavorite != null) {
                SheetActionRow(
                    icon = if (isFavorite) Icons.Rounded.Favorite else Icons.Rounded.FavoriteBorder,
                    label = if (isFavorite) "取消红心收藏" else "加入我喜欢的音乐",
                    tint = if (isFavorite) c.accent else c.inkPrimary,
                    iconTint = if (isFavorite) c.accent else c.inkSecondary,
                    onClick = {
                        onDismiss()
                        onToggleFavorite()
                    },
                )
            }
            if (onAddToPlaylist != null) {
                SheetActionRow(
                    icon = Icons.AutoMirrored.Rounded.PlaylistAdd,
                    label = "添加到歌单",
                    onClick = {
                        onDismiss()
                        onAddToPlaylist()
                    },
                )
            }
            if (onRemove != null) {
                HorizontalDivider(modifier = Modifier.padding(vertical = 6.dp), color = c.hairline)
                SheetActionRow(
                    icon = Icons.Rounded.DeleteOutline,
                    label = "从当前列表移除",
                    tint = c.danger,
                    iconTint = c.danger,
                    onClick = {
                        onDismiss()
                        onRemove()
                    },
                )
            }
        }
    }
}

@Composable
private fun SheetActionRow(
    icon: ImageVector,
    label: String,
    onClick: () -> Unit,
    tint: Color = CloudyTheme.colors.inkPrimary,
    iconTint: Color = CloudyTheme.colors.inkSecondary,
) {
    Row(
        modifier = Modifier
            .fillMaxWidth()
            .clip(RoundedCornerShape(CloudyCorners.Card))
            .clickable(onClick = onClick)
            .padding(horizontal = 8.dp, vertical = 13.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Icon(imageVector = icon, contentDescription = null, tint = iconTint, modifier = Modifier.size(20.dp))
        Spacer(Modifier.width(14.dp))
        Text(
            text = label,
            fontSize = 14.5.sp,
            fontWeight = FontWeight.Medium,
            color = tint,
        )
    }
}

/**
 * Refined desktop-aligned dialog (`26dp` corner, clean typography, capsule footer buttons).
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
    Dialog(
        onDismissRequest = onDismissRequest,
        properties = DialogProperties(usePlatformDefaultWidth = false),
    ) {
        Surface(
            modifier = Modifier
                .fillMaxWidth()
                .padding(horizontal = 24.dp)
                .clip(RoundedCornerShape(CloudyCorners.Dialog))
                .border(1.dp, c.hairline, RoundedCornerShape(CloudyCorners.Dialog)),
            color = if (c.isDark) Color(0xFF1E1E24) else Color(0xFFFFFFFF),
            shadowElevation = 20.dp,
        ) {
            Column(modifier = Modifier.padding(22.dp)) {
                Text(
                    text = title,
                    fontSize = 18.sp,
                    fontWeight = FontWeight.Bold,
                    color = c.inkPrimary,
                )
                if (!subtitle.isNullOrBlank()) {
                    Spacer(Modifier.height(4.dp))
                    Text(
                        text = subtitle,
                        style = MaterialTheme.typography.bodyMedium,
                        color = c.inkSecondary,
                    )
                }
                Spacer(Modifier.height(14.dp))
                content()
                Spacer(Modifier.height(20.dp))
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
            .height(46.dp)
            .clip(RoundedCornerShape(CloudyCorners.Card))
            .background(if (c.isDark) Color(0xFF282830) else Color(0xFFF4F4F7))
            .border(1.dp, borderColor, RoundedCornerShape(CloudyCorners.Card))
            .padding(horizontal = 14.dp),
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
                    fontSize = 13.5.sp,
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
            .height(38.dp)
            .clip(CircleShape)
            .background(bg)
            .clickable(enabled = enabled, onClick = onClick)
            .padding(horizontal = 18.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.Center,
    ) {
        if (icon != null) {
            Icon(icon, contentDescription = null, tint = fg, modifier = Modifier.size(16.dp))
            Spacer(Modifier.width(6.dp))
        }
        Text(
            text = label,
            fontSize = 13.5.sp,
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
            .height(38.dp)
            .clip(CircleShape)
            .background(if (isDanger) c.dangerSoft else c.hoverVeil)
            .border(1.dp, if (isDanger) c.danger.copy(alpha = 0.25f) else c.hairline, CircleShape)
            .clickable(enabled = enabled, onClick = onClick)
            .padding(horizontal = 16.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.Center,
    ) {
        if (icon != null) {
            Icon(icon, contentDescription = null, tint = fg, modifier = Modifier.size(16.dp))
            Spacer(Modifier.width(6.dp))
        }
        Text(
            text = label,
            fontSize = 13.5.sp,
            fontWeight = FontWeight.SemiBold,
            color = fg,
            maxLines = 1,
        )
    }
}

/**
 * Apple / Desktop-aligned sleek capsule toggle switch (`44×25dp`).
 */
@Composable
fun CloudySwitch(
    checked: Boolean,
    onCheckedChange: (Boolean) -> Unit,
    modifier: Modifier = Modifier,
) {
    val c = CloudyTheme.colors
    val trackColor by animateColorAsState(
        targetValue = if (checked) c.accent else c.segTrack,
        animationSpec = tween(200),
        label = "switchTrack",
    )
    val knobOffset by animateDpAsState(
        targetValue = if (checked) 19.dp else 0.dp,
        animationSpec = spring(dampingRatio = 0.78f, stiffness = Spring.StiffnessMedium),
        label = "switchKnob",
    )

    Box(
        modifier = modifier
            .width(44.dp)
            .height(25.dp)
            .clip(CircleShape)
            .background(trackColor)
            .clickable(
                interactionSource = remember { MutableInteractionSource() },
                indication = null,
                onClick = { onCheckedChange(!checked) },
            )
            .padding(3.dp),
        contentAlignment = Alignment.CenterStart,
    ) {
        Box(
            modifier = Modifier
                .offset(x = knobOffset)
                .size(19.dp)
                .shadow(2.dp, CircleShape)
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
