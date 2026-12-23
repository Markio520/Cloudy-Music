package com.markio520.cloudymusic.ui.screens

import com.markio520.cloudymusic.ui.components.CloudyIcons
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyListScope
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.rounded.PlaylistPlay
import androidx.compose.material.icons.rounded.Add
import androidx.compose.material.icons.rounded.DeleteOutline
import androidx.compose.material.icons.rounded.Edit
import androidx.compose.material.icons.rounded.Favorite
import androidx.compose.material.icons.rounded.MoreVert
import androidx.compose.material.icons.rounded.PushPin
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.Stable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import com.markio520.cloudymusic.model.PlaylistItem
import com.markio520.cloudymusic.ui.components.CloudyDialog
import com.markio520.cloudymusic.ui.components.CloudyDropdownMenu
import com.markio520.cloudymusic.ui.components.CloudyMenuItem
import com.markio520.cloudymusic.ui.components.CloudyTextField
import com.markio520.cloudymusic.ui.components.CoverArt
import com.markio520.cloudymusic.ui.theme.CloudyCorners
import com.markio520.cloudymusic.ui.theme.CloudyTheme
import com.markio520.cloudymusic.ui.theme.CloudyType

/** Dialog state for creating / renaming / deleting playlists (moved here from 我的). */
@Stable
class PlaylistEditState {
    var creating by mutableStateOf(false)
    var newName by mutableStateOf("")
    var renameTarget by mutableStateOf<PlaylistItem?>(null)
    var renameText by mutableStateOf("")
    var deleteTarget by mutableStateOf<PlaylistItem?>(null)
}

@Composable
fun rememberPlaylistEditState() = remember { PlaylistEditState() }

/**
 * 音乐库 → 歌单 segment (design 07): 我喜欢的音乐, then 我创建的 (small + on the header creates a playlist) and 导入的.
 */
fun LazyListScope.libraryPlaylistItems(
    playlists: List<PlaylistItem>,
    importedIds: Set<String>,
    favoriteCount: Int,
    edit: PlaylistEditState,
    onOpenFavorites: () -> Unit,
    onOpenPlaylist: (PlaylistItem) -> Unit,
    onPinPlaylist: ((PlaylistItem) -> Unit)?,
) {
    val created = playlists.filterNot { it.id in importedIds }
    val imported = playlists.filter { it.id in importedIds }
    item(key = "pl_favorites") {
        PlaylistEntryRow(
            title = "我喜欢的音乐",
            subtitle = "$favoriteCount 首",
            icon = CloudyIcons.HeartFilled,
            iconTint = Color.White,
            tile = Brush.linearGradient(listOf(Color(0xFFF2545B), Color(0xFFB3122E))),
            onClick = onOpenFavorites,
        )
    }
    item(key = "pl_created_header") {
        PlaylistGroupHeader("我创建的 · ${created.size}", onAdd = { edit.creating = true })
    }
    items(created, key = { "pl_${it.id}" }) { pl -> PlaylistRow(pl, edit, onOpenPlaylist, onPinPlaylist) }
    // 导入的: only when there is something to show; importing itself lives in the header + menu.
    if (imported.isNotEmpty()) {
        item(key = "pl_imported_header") { PlaylistGroupHeader("导入的 · ${imported.size}") }
        items(imported, key = { "pl_${it.id}" }) { pl -> PlaylistRow(pl, edit, onOpenPlaylist, onPinPlaylist) }
    }
}

@Composable
private fun PlaylistGroupHeader(text: String, onAdd: (() -> Unit)? = null) {
    val c = CloudyTheme.colors
    Row(
        modifier = Modifier.fillMaxWidth().padding(start = 20.dp, end = 10.dp, top = 20.dp, bottom = 8.dp),
        horizontalArrangement = Arrangement.SpaceBetween,
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Text(
            text = text,
            fontSize = CloudyType.Secondary,
            fontWeight = FontWeight.SemiBold,
            color = c.inkSecondary,
        )
        if (onAdd != null) {
            // Small + (owner request): replaces the former 「新建歌单…」 row.
            Box(
                modifier = Modifier
                    .size(28.dp)
                    .clip(CircleShape)
                    .clickable(onClickLabel = "新建歌单", onClick = onAdd),
                contentAlignment = Alignment.Center,
            ) {
                Icon(CloudyIcons.Add, contentDescription = "新建歌单", tint = c.inkSecondary, modifier = Modifier.size(18.dp))
            }
        }
    }
}

@Composable
private fun PlaylistEntryRow(
    title: String,
    icon: ImageVector,
    onClick: () -> Unit,
    subtitle: String? = null,
    iconTint: Color? = null,
    tile: Brush? = null,
) {
    val c = CloudyTheme.colors
    Row(
        modifier = Modifier
            .fillMaxWidth()
            .height(64.dp)
            .clickable(onClick = onClick)
            .padding(horizontal = 20.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Box(
            modifier = Modifier
                .size(48.dp)
                .clip(RoundedCornerShape(CloudyCorners.Small))
                .then(if (tile != null) Modifier.background(tile) else Modifier.background(c.segTrack)),
            contentAlignment = Alignment.Center,
        ) {
            Icon(icon, contentDescription = null, tint = iconTint ?: c.inkPrimary, modifier = Modifier.size(22.dp))
        }
        Spacer(Modifier.width(12.dp))
        Column(Modifier.weight(1f)) {
            Text(title, fontSize = CloudyType.Body, color = c.inkPrimary, maxLines = 1, overflow = TextOverflow.Ellipsis)
            if (subtitle != null) {
                Text(subtitle, fontSize = CloudyType.Secondary, color = c.inkSecondary, maxLines = 1, overflow = TextOverflow.Ellipsis)
            }
        }
    }
}

@Composable
private fun PlaylistRow(
    pl: PlaylistItem,
    edit: PlaylistEditState,
    onOpenPlaylist: (PlaylistItem) -> Unit,
    onPinPlaylist: ((PlaylistItem) -> Unit)?,
) {
    val c = CloudyTheme.colors
    var menu by remember { mutableStateOf(false) }
    Row(
        modifier = Modifier
            .fillMaxWidth()
            .height(64.dp)
            .clickable { onOpenPlaylist(pl) }
            .padding(start = 20.dp, end = 6.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        CoverArt(coverUri = pl.coverUri, size = 48.dp, cornerRadius = CloudyCorners.Small, seed = pl.id)
        Spacer(Modifier.width(12.dp))
        Column(Modifier.weight(1f)) {
            Text(pl.name, fontSize = CloudyType.Body, color = c.inkPrimary, maxLines = 1, overflow = TextOverflow.Ellipsis)
            Text("${pl.trackCount} 首", fontSize = CloudyType.Secondary, color = c.inkSecondary)
        }
        Box {
            IconButton(onClick = { menu = true }) {
                Icon(CloudyIcons.MoreV, contentDescription = "歌单操作", tint = c.inkMuted, modifier = Modifier.size(20.dp))
            }
            CloudyDropdownMenu(expanded = menu, onDismissRequest = { menu = false }) {
                CloudyMenuItem(label = "打开歌单", icon = Icons.AutoMirrored.Rounded.PlaylistPlay, onClick = {
                    menu = false
                    onOpenPlaylist(pl)
                })
                if (onPinPlaylist != null) {
                    CloudyMenuItem(label = "固定到桌面", icon = Icons.Rounded.PushPin, onClick = {
                        menu = false
                        onPinPlaylist(pl)
                    })
                }
                CloudyMenuItem(label = "重命名…", icon = CloudyIcons.Edit, onClick = {
                    menu = false
                    edit.renameTarget = pl
                    edit.renameText = pl.name
                })
                CloudyMenuItem(label = "删除歌单…", icon = CloudyIcons.Trash, onClick = {
                    menu = false
                    edit.deleteTarget = pl
                })
            }
        }
    }
}

@Composable
fun PlaylistEditDialogs(
    edit: PlaylistEditState,
    onCreatePlaylist: (String) -> Unit,
    onRenamePlaylist: (String, String) -> Unit,
    onDeletePlaylist: (String) -> Unit,
) {
    val c = CloudyTheme.colors
    if (edit.creating) {
        CloudyDialog(
            title = "新建歌单",
            subtitle = "创建本地离线歌单，连接私人云后可自动双向同步。",
            onDismissRequest = { edit.creating = false },
            confirmLabel = "创建",
            confirmEnabled = edit.newName.isNotBlank(),
            onConfirm = {
                if (edit.newName.isNotBlank()) {
                    onCreatePlaylist(edit.newName)
                    edit.newName = ""
                    edit.creating = false
                }
            },
        ) {
            CloudyTextField(value = edit.newName, onValueChange = { edit.newName = it }, placeholder = "输入歌单名称")
        }
    }
    edit.renameTarget?.let { pl ->
        CloudyDialog(
            title = "重命名歌单",
            onDismissRequest = { edit.renameTarget = null },
            confirmLabel = "保存",
            confirmEnabled = edit.renameText.isNotBlank(),
            onConfirm = {
                if (edit.renameText.isNotBlank()) {
                    onRenamePlaylist(pl.id, edit.renameText)
                    edit.renameTarget = null
                }
            },
        ) {
            CloudyTextField(value = edit.renameText, onValueChange = { edit.renameText = it }, placeholder = "输入新名称")
        }
    }
    edit.deleteTarget?.let { pl ->
        CloudyDialog(
            title = "确认删除歌单",
            onDismissRequest = { edit.deleteTarget = null },
            confirmLabel = "删除",
            isDanger = true,
            onConfirm = {
                onDeletePlaylist(pl.id)
                edit.deleteTarget = null
            },
        ) {
            Text(
                text = "确定删除歌单「${pl.name}」吗？手机上的本地音频文件不会被删除。",
                style = MaterialTheme.typography.bodyMedium,
                color = c.inkSecondary,
            )
        }
    }
}
