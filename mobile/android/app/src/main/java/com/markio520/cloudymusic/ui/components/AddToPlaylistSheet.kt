package com.markio520.cloudymusic.ui.components

import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.Icon
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.TriStateCheckbox
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.state.ToggleableState
import androidx.compose.foundation.selection.triStateToggleable
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import com.markio520.cloudymusic.model.PlaylistItem
import com.markio520.cloudymusic.ui.theme.CloudyCorners
import com.markio520.cloudymusic.ui.theme.CloudyTheme
import com.markio520.cloudymusic.ui.theme.CloudyType

/**
 * 添加到歌单, for one song or a batch: the sheet of playlists, then the name dialog after 新建歌单.
 * A null [included] means membership is still being read, so no playlist can be picked yet.
 */
@Composable
fun AddToPlaylistFlow(
    title: String,
    subtitle: String,
    coverUri: String,
    coverSeed: String,
    playlists: List<PlaylistItem>,
    included: Set<String>?,
    createTitle: String,
    onCreate: (String) -> Unit,
    onApply: (add: Set<String>, remove: Set<String>) -> Unit,
    onDismiss: () -> Unit,
    partial: Set<String> = emptySet(),
) {
    var query by rememberSaveable { mutableStateOf("") }
    // Only touched destinations change. A second tap restores the initial state, including partial membership.
    var changed by remember(included, partial) { mutableStateOf(emptySet<String>()) }
    val visible = remember(playlists, query) { playlists.filter { it.name.contains(query.trim(), ignoreCase = true) } }
    var creating by remember { mutableStateOf(false) }
    var name by remember { mutableStateOf("") }
    if (creating) {
        CloudyDialog(
            title = createTitle,
            onDismissRequest = onDismiss,
            onSecondary = { creating = false },
            onBack = { creating.also { creating = false } },
            confirmLabel = "新建并加入",
            confirmEnabled = name.isNotBlank(),
            dismissLabel = "返回",
            onConfirm = { onCreate(name) },
        ) {
            CloudyTextField(value = name, onValueChange = { name = it }, placeholder = "歌单名称")
        }
        return
    }
    val c = CloudyTheme.colors
    CloudySheet(onDismiss = onDismiss) {
        Row(
            Modifier.fillMaxWidth().padding(start = 20.dp, end = 20.dp, bottom = 14.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(12.dp),
        ) {
            CoverArt(coverUri = coverUri, size = 48.dp, cornerRadius = CloudyCorners.Small, seed = coverSeed)
            Column(Modifier.weight(1f)) {
                Text(title, fontSize = CloudyType.DialogTitle, fontWeight = FontWeight.Bold, color = c.inkPrimary)
                Text(
                    subtitle, fontSize = CloudyType.Secondary, color = c.inkSecondary,
                    maxLines = 1, overflow = TextOverflow.Ellipsis,
                )
            }
        }
        if (playlists.isNotEmpty()) {
            CloudyTextField(
                value = query, onValueChange = { query = it }, placeholder = "搜索歌单",
                leadingIcon = CloudyIcons.Search, modifier = Modifier.fillMaxWidth().padding(horizontal = 20.dp),
            )
        }
        if (included == null) {
            LinearProgressIndicator(Modifier.fillMaxWidth().padding(horizontal = 20.dp, vertical = 8.dp), color = c.accent)
            Text("正在读取歌单…", modifier = Modifier.padding(horizontal = 20.dp), color = c.inkSecondary, fontSize = CloudyType.Small)
        }
        LazyColumn(Modifier.weight(1f, fill = false), contentPadding = PaddingValues(bottom = 12.dp)) {
            item {
                PickRow(onClick = { creating = true }, enabled = changed.isEmpty(), leading = {
                    Box(
                        Modifier.size(48.dp).clip(RoundedCornerShape(CloudyCorners.Small)).background(c.accentSoft),
                        contentAlignment = Alignment.Center,
                    ) { Icon(CloudyIcons.Add, null, tint = c.accent, modifier = Modifier.size(22.dp)) }
                }) {
                    Text("新建歌单", fontSize = CloudyType.Body, fontWeight = FontWeight.SemiBold, color = c.accentInk)
                }
            }
            if (visible.isEmpty() && query.isNotBlank()) item {
                Text("没有匹配的歌单", color = c.inkSecondary, modifier = Modifier.padding(horizontal = 20.dp))
            }
            items(visible, key = { it.id }) { pl ->
                val original = included?.contains(pl.id) == true
                val checked = when {
                    pl.id in changed -> if (original) ToggleableState.Off else ToggleableState.On
                    original -> ToggleableState.On
                    pl.id in partial -> ToggleableState.Indeterminate
                    else -> ToggleableState.Off
                }
                PickRow(
                    onClick = { changed = if (pl.id in changed) changed - pl.id else changed + pl.id },
                    enabled = included != null,
                    checked = checked,
                    leading = { CoverArt(coverUri = pl.coverUri, size = 48.dp, cornerRadius = CloudyCorners.Small, seed = pl.name) },
                    trailing = { TriStateCheckbox(state = checked, onClick = null, enabled = included != null) },
                ) {
                    Column {
                        Text(
                            pl.name, fontSize = CloudyType.Body, color = c.inkPrimary,
                            maxLines = 1, overflow = TextOverflow.Ellipsis,
                        )
                        val status = when {
                            pl.id in changed -> if (original) "将移出" else "将加入"
                            original -> "已添加"
                            pl.id in partial -> "部分已添加"
                            else -> "${pl.trackCount} 首"
                        }
                        Text(status, fontSize = CloudyType.Small, color = if (original && pl.id in changed) c.danger else c.inkSecondary)
                    }
                }
            }
        }
        if (included != null && playlists.isNotEmpty()) {
            val remove = changed.intersect(included)
            val add = changed - remove
            Row(
                Modifier.fillMaxWidth().padding(horizontal = 20.dp, vertical = 8.dp),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Text(
                    if (changed.isEmpty()) "勾选加入，取消勾选移出" else "加入 ${add.size} 个 · 移出 ${remove.size} 个",
                    modifier = Modifier.weight(1f), color = c.inkSecondary, fontSize = CloudyType.Small,
                )
                CloudyPrimaryButton(label = "保存", enabled = changed.isNotEmpty(), onClick = { onApply(add, remove) })
            }
        }
    }
}

@Composable
private fun PickRow(
    onClick: () -> Unit,
    enabled: Boolean,
    checked: ToggleableState? = null,
    leading: @Composable () -> Unit,
    trailing: (@Composable () -> Unit)? = null,
    content: @Composable () -> Unit,
) {
    Row(
        Modifier.fillMaxWidth().heightIn(min = 64.dp).then(
            if (checked == null) Modifier.clickable(enabled = enabled, onClick = onClick)
            else Modifier.triStateToggleable(checked, enabled = enabled, role = Role.Checkbox, onClick = onClick),
        )
            .padding(horizontal = 20.dp, vertical = 8.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        leading()
        Box(Modifier.weight(1f)) { content() }
        trailing?.invoke()
    }
}
