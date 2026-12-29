package com.markio520.cloudymusic.ui.components

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ColumnScope
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.RowScope
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.drawBehind
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.layout.Layout
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Constraints
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import com.markio520.cloudymusic.ui.theme.CloudyCorners
import com.markio520.cloudymusic.ui.theme.CloudyTheme
import com.markio520.cloudymusic.ui.theme.CloudyType

/*
 * Building blocks of the final-design tool pages (mock 18–26: 我的 / 听歌统计 / 下载 / 本地与扫描 /
 * 音源管理 / 私人云 / 设置). Sizes follow the mock CSS 1:1 (`.topbar`, `.head .h30`, `.ghdr`, `.card`,
 * `.srow`, `.ico-tile`, `.note`).
 */

/** Keep the line glyph small, with a full touch target on both sides. */
@Composable
fun PlainIconButton(
    icon: ImageVector,
    contentDescription: String,
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
    tint: Color = CloudyTheme.colors.inkPrimary,
    iconSize: Dp = 22.dp,
) {
    Box(
        modifier = modifier
            .size(48.dp)
            .clip(CircleShape)
            .clickable(role = Role.Button, onClick = onClick),
        contentAlignment = Alignment.Center,
    ) {
        Icon(icon, contentDescription = contentDescription, tint = tint, modifier = Modifier.size(iconSize))
    }
}

/** 52dp sub-page bar: plain back chevron on the left, optional plain actions on the right. */
@Composable
fun PageTopBar(
    onBack: (() -> Unit)?,
    modifier: Modifier = Modifier,
    actions: @Composable RowScope.() -> Unit = {},
) {
    Row(
        modifier = modifier
            .fillMaxWidth()
            .heightIn(min = 52.dp)
            .padding(horizontal = 8.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        if (onBack != null) {
            PlainIconButton(icon = CloudyIcons.Back, contentDescription = "返回", onClick = onBack)
        }
        Spacer(Modifier.weight(1f))
        actions()
    }
}

/** Large 24sp page title under the top bar, with an optional 12.5sp line below it. */
@Composable
fun PageTitle(
    title: String,
    modifier: Modifier = Modifier,
    subtitle: String? = null,
    subtitleColor: Color = CloudyTheme.colors.inkSecondary,
    trailing: @Composable RowScope.() -> Unit = {},
) {
    val c = CloudyTheme.colors
    Row(
        modifier = modifier
            .fillMaxWidth()
            .padding(horizontal = 20.dp),
        verticalAlignment = Alignment.Bottom,
    ) {
        Column(Modifier.weight(1f)) {
            Text(title, style = MaterialTheme.typography.displaySmall, color = c.inkPrimary, maxLines = 2, overflow = TextOverflow.Ellipsis)
            if (!subtitle.isNullOrBlank()) {
                Text(
                    subtitle,
                    modifier = Modifier.padding(top = 2.dp),
                    style = MaterialTheme.typography.bodyMedium,
                    color = subtitleColor,
                )
            }
        }
        trailing()
    }
}

/** Group caption above a [GroupCard] (12.5sp, muted, aligned with the row text). */
@Composable
fun GroupHeader(text: String, modifier: Modifier = Modifier, topSpacing: Dp = 28.dp) {
    Text(
        text = text,
        modifier = modifier.padding(start = 36.dp, end = 36.dp, top = topSpacing, bottom = 8.dp),
        fontSize = CloudyType.Secondary,
        fontWeight = FontWeight.SemiBold,
        color = CloudyTheme.colors.inkSecondary,
    )
}

/** Footnote under a group card. */
@Composable
fun GroupNote(text: String, modifier: Modifier = Modifier) {
    Text(
        text = text,
        modifier = modifier.padding(start = 36.dp, end = 36.dp, top = 8.dp),
        style = MaterialTheme.typography.bodyMedium,
        color = CloudyTheme.colors.inkSecondary,
    )
}

/** Rounded 20dp grouped card with a hairline edge, 20dp from the screen edges. */
@Composable
fun GroupCard(
    modifier: Modifier = Modifier,
    horizontalMargin: Dp = 20.dp,
    onClick: (() -> Unit)? = null,
    content: @Composable ColumnScope.() -> Unit,
) {
    val c = CloudyTheme.colors
    val shape = RoundedCornerShape(CloudyCorners.Pane)
    Column(
        modifier = modifier
            .padding(horizontal = horizontalMargin)
            .fillMaxWidth()
            .clip(shape)
            .background(c.surface)
            .border(0.5.dp, c.hairline, shape)
            .then(if (onClick != null) Modifier.clickable(onClick = onClick) else Modifier),
        content = content,
    )
}

/** Solid coloured square with a white line glyph (mock `.ico-tile`). */
@Composable
fun IconTile(
    icon: ImageVector,
    background: Color,
    modifier: Modifier = Modifier,
    size: Dp = 28.dp,
    iconSize: Dp = 16.dp,
    corner: Dp = 8.dp,
    tint: Color = Color.White,
) {
    Box(
        modifier = modifier
            .size(size)
            .clip(RoundedCornerShape(corner))
            .background(background),
        contentAlignment = Alignment.Center,
    ) {
        Icon(icon, contentDescription = null, tint = tint, modifier = Modifier.size(iconSize))
    }
}

/**
 * One 48dp settings-style row (60dp with a subtitle): leading slot, 15sp title, optional muted value
 * and chevron or a custom trailing control. [divider] draws the hairline above the row, starting at
 * [dividerStart] (52dp when the rows carry a leading tile/icon).
 */
@Composable
fun GroupRow(
    title: String,
    modifier: Modifier = Modifier,
    subtitle: String? = null,
    subtitleColor: Color = CloudyTheme.colors.inkSecondary,
    value: String? = null,
    valueColor: Color = CloudyTheme.colors.inkSecondary,
    onClick: (() -> Unit)? = null,
    chevron: Boolean = onClick != null,
    leading: (@Composable () -> Unit)? = null,
    trailing: (@Composable () -> Unit)? = null,
    titleColor: Color = CloudyTheme.colors.inkPrimary,
    titleWeight: FontWeight = FontWeight.Normal,
    divider: Boolean = false,
    dividerStart: Dp = if (leading != null) 52.dp else 16.dp,
    enabled: Boolean = true,
) {
    val c = CloudyTheme.colors
    val line = c.hairline
    Row(
        modifier = modifier
            .fillMaxWidth()
            .heightIn(min = if (subtitle != null) 60.dp else 48.dp)
            .drawBehind {
                if (divider) {
                    val y = 0.25.dp.toPx()
                    drawLine(line, Offset(dividerStart.toPx(), y), Offset(size.width, y), strokeWidth = 0.5.dp.toPx())
                }
            }
            .then(if (onClick != null) Modifier.clickable(enabled = enabled, onClick = onClick) else Modifier)
            .padding(horizontal = 16.dp, vertical = 6.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        leading?.invoke()
        val label: @Composable () -> Unit = {
            Column {
                Text(
                    text = title,
                    fontSize = CloudyType.Body,
                    fontWeight = titleWeight,
                    color = if (enabled) titleColor else c.inkMuted,
                    maxLines = 2,
                    overflow = TextOverflow.Ellipsis,
                )
                if (!subtitle.isNullOrBlank()) {
                    Text(
                        text = subtitle,
                        style = MaterialTheme.typography.bodyMedium,
                        color = subtitleColor,
                        maxLines = 2,
                        overflow = TextOverflow.Ellipsis,
                    )
                }
            }
        }
        if (value.isNullOrBlank()) {
            Box(Modifier.weight(1f)) { label() }
        } else {
            // Measure the actual font and the space left by icons and switches.
            // If they compete, keep the label intact and put the value below it.
            Layout(
                modifier = Modifier.weight(1f),
                content = {
                    label()
                    Text(value, fontSize = CloudyType.Value, color = valueColor, maxLines = 2, overflow = TextOverflow.Ellipsis)
                },
            ) { children, constraints ->
                val loose = constraints.copy(minWidth = 0, minHeight = 0)
                val detail = children[1].measure(loose)
                val room = constraints.maxWidth - detail.width - 10.dp.roundToPx()
                val stacked = room < children[0].maxIntrinsicWidth(Constraints.Infinity)
                val name = children[0].measure(if (stacked) loose else loose.copy(maxWidth = room))
                val height = if (stacked) name.height + detail.height else maxOf(name.height, detail.height)
                layout(constraints.maxWidth, height) {
                    name.placeRelative(0, if (stacked) 0 else (height - name.height) / 2)
                    if (stacked) detail.placeRelative(0, name.height)
                    else detail.placeRelative(constraints.maxWidth - detail.width, (height - detail.height) / 2)
                }
            }
        }
        if (chevron) {
            Icon(CloudyIcons.ChevronRight, contentDescription = null, tint = c.inkMuted, modifier = Modifier.size(16.dp))
        }
        trailing?.invoke()
    }
}
