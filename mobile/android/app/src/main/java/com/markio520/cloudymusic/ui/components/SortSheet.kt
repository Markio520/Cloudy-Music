package com.markio520.cloudymusic.ui.components

import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.selection.selectable
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.semantics.stateDescription
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import com.markio520.cloudymusic.ui.theme.CloudyTheme
import com.markio520.cloudymusic.ui.theme.CloudyType

/*
 * The pieces every sort panel is made of, inside a [CloudySheet]: a title row, plain text rows and a hairline.
 * No cards and no 完成; tapping outside (or back) closes.
 */

/** Title, and for a sort that has a direction the one button that turns it around without closing the panel. */
@Composable
internal fun SortSheetHeader(title: String, ascending: Boolean? = null, onToggle: () -> Unit = {}) {
    val c = CloudyTheme.colors
    Row(Modifier.fillMaxWidth().heightIn(min = 52.dp).padding(horizontal = 20.dp), verticalAlignment = Alignment.CenterVertically) {
        Text(title, Modifier.weight(1f), fontSize = CloudyType.DialogTitle, fontWeight = FontWeight.Bold, color = c.inkPrimary)
        if (ascending == null) return@Row
        val direction = if (ascending) "正序" else "倒序"
        Box(
            Modifier
                .heightIn(min = 48.dp)
                .clip(CircleShape)
                .clickable(role = Role.Button, onClickLabel = "切换为${if (ascending) "倒序" else "正序"}", onClick = onToggle)
                .semantics { stateDescription = "当前$direction，点按切换" },
            contentAlignment = Alignment.Center,
        ) {
            Row(
                Modifier.clip(CircleShape).background(c.segTrack).heightIn(min = 34.dp).padding(start = 12.dp, end = 14.dp),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(6.dp),
            ) {
                Icon(CloudyIcons.Sort, contentDescription = null, tint = c.inkPrimary, modifier = Modifier.size(16.dp))
                Text(direction, fontSize = CloudyType.Value, fontWeight = FontWeight.SemiBold, color = c.inkPrimary)
            }
        }
    }
}

/** A plain text row; the chosen one is red with a tick. */
@Composable
internal fun SortRow(label: String, selected: Boolean, onClick: () -> Unit) {
    val c = CloudyTheme.colors
    Row(
        Modifier
            .fillMaxWidth()
            .heightIn(min = 48.dp)
            .selectable(selected, role = Role.RadioButton, onClick = onClick)
            .padding(horizontal = 20.dp, vertical = 6.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Text(
            label,
            Modifier.weight(1f),
            fontSize = CloudyType.Body,
            fontWeight = if (selected) FontWeight.SemiBold else FontWeight.Normal,
            color = if (selected) c.accentInk else c.inkPrimary,
        )
        if (selected) Icon(CloudyIcons.Check, contentDescription = null, tint = c.accent, modifier = Modifier.size(18.dp))
    }
}

/** Sets apart what follows the sort choices (按此顺序保存, 调整顺序, filters). */
@Composable
internal fun SortDivider() {
    HorizontalDivider(Modifier.padding(horizontal = 20.dp, vertical = 6.dp), thickness = 1.dp, color = CloudyTheme.colors.hairline)
}

/** A row that does something rather than choosing a sort. */
@Composable
internal fun SortActionRow(label: String, onClick: () -> Unit) {
    Row(
        Modifier.fillMaxWidth().heightIn(min = 48.dp).clickable(role = Role.Button, onClick = onClick)
            .padding(horizontal = 20.dp, vertical = 6.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) { Text(label, fontSize = CloudyType.Body, color = CloudyTheme.colors.inkPrimary) }
}
