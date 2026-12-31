package com.markio520.cloudymusic.ui.screens

import androidx.compose.foundation.layout.heightIn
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
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.sizeIn
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyListScope
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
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
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.markio520.cloudymusic.model.PlaylistItem
import com.markio520.cloudymusic.model.PlaylistSort
import com.markio520.cloudymusic.ui.components.CloudyDialog
import com.markio520.cloudymusic.ui.components.CloudyMenuSheet
import com.markio520.cloudymusic.ui.components.CloudyMenuItem
import com.markio520.cloudymusic.ui.components.CloudyTextField
import com.markio520.cloudymusic.ui.components.CoverArt
import com.markio520.cloudymusic.ui.components.ReorderHandle
import com.markio520.cloudymusic.ui.components.ReorderState
import com.markio520.cloudymusic.ui.components.SortLabel
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import com.markio520.cloudymusic.ui.components.reorderRow
import com.markio520.cloudymusic.ui.theme.CloudyCorners
import com.markio520.cloudymusic.ui.theme.CloudyTheme
import com.markio520.cloudymusic.ui.theme.CloudyType
import androidx.compose.foundation.verticalScroll
import androidx.compose.foundation.rememberScrollState
import com.markio520.cloudymusic.ui.components.SortSheetHeader
import com.markio520.cloudymusic.ui.components.SortRow
import com.markio520.cloudymusic.ui.components.SortDivider
import com.markio520.cloudymusic.ui.components.SortActionRow
import com.markio520.cloudymusic.ui.components.CloudySheet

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
    groups: Pair<List<PlaylistItem>, List<PlaylistItem>>,
    favoriteCount: Int,
    edit: PlaylistEditState,
    onOpenFavorites: () -> Unit,
    onOpenPlaylist: (PlaylistItem) -> Unit,
    onPinPlaylist: ((PlaylistItem) -> Unit)?,
    sort: PlaylistSort,
    onSort: (PlaylistSort) -> Unit,
    /** Set while the order is being changed; its items are in saved order. */
    reorder: ReorderState<PlaylistItem>?,
    onReorder: (Boolean) -> Unit,
) {
    if (reorder != null) {
        item(key = "pl_order_header") {
            PlaylistGroupHeader("调整顺序") {
                Box(
                    modifier = Modifier.sizeIn(minWidth = 48.dp, minHeight = 48.dp)
                        .clip(CircleShape).clickable(role = Role.Button) { onReorder(false) }
                        .padding(horizontal = 10.dp),
                    contentAlignment = Alignment.Center,
                ) {
                    Text(
                        "完成",
                        color = CloudyTheme.colors.accentInk,
                        fontSize = CloudyType.Action,
                        fontWeight = FontWeight.SemiBold,
                    )
                }
            }
        }
        items(reorder.items, key = { "pl_${it.id}" }, contentType = { "playlist" }) { pl -> PlaylistOrderRow(pl, reorder, reorderRow(reorder, "pl_${pl.id}")) }
        return
    }
    val (created, imported) = groups
    val totalPlaylists = created.size + imported.size
    item(key = "pl_toolbar") {
        Row(
            modifier = Modifier.fillMaxWidth().heightIn(min = 52.dp).padding(start = 20.dp, end = 14.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            androidx.compose.material3.Text(
                text = "$totalPlaylists 个歌单",
                modifier = Modifier.weight(1f),
                fontSize = CloudyType.Secondary,
                color = CloudyTheme.colors.inkSecondary,
            )
            // Moved here from the 「我创建的」 header (design note): sorts 我创建的 and 导入的 together.
            if (totalPlaylists > 1) PlaylistSortButton(sort, onSort, onReorder)
        }
    }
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
        PlaylistGroupHeader("我创建的 · ${created.size}") {
            // Small + (owner request): replaces the former 「新建歌单…」 row.
            HeaderButton(CloudyIcons.Add, "新建歌单") { edit.creating = true }
        }
    }
    items(created, key = { "pl_${it.id}" }, contentType = { "playlist" }) { pl -> PlaylistRow(pl, edit, onOpenPlaylist, onPinPlaylist) }
    // 导入的: only when there is something to show; importing itself lives in the header + menu.
    if (imported.isNotEmpty()) {
        item(key = "pl_imported_header") { PlaylistGroupHeader("导入的 · ${imported.size}") }
        items(imported, key = { "pl_${it.id}" }, contentType = { "playlist" }) { pl -> PlaylistRow(pl, edit, onOpenPlaylist, onPinPlaylist) }
    }
}

@Composable
private fun PlaylistGroupHeader(text: String, actions: @Composable () -> Unit = {}) {
    val c = CloudyTheme.colors
    Row(
        modifier = Modifier.fillMaxWidth().padding(start = 20.dp, end = 10.dp, top = 8.dp).heightIn(min = 48.dp),
        horizontalArrangement = Arrangement.spacedBy(4.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Text(
            text = text,
            modifier = Modifier.weight(1f),
            fontSize = CloudyType.Secondary,
            fontWeight = FontWeight.SemiBold,
            color = c.inkSecondary,
        )
        Row(verticalAlignment = Alignment.CenterVertically) { actions() }
    }
}

@Composable
private fun HeaderButton(icon: ImageVector, label: String, onClick: () -> Unit) {
    Box(
        modifier = Modifier.size(48.dp).clip(CircleShape).clickable(role = Role.Button, onClick = onClick),
        contentAlignment = Alignment.Center,
    ) {
        Icon(icon, contentDescription = label, tint = CloudyTheme.colors.inkSecondary, modifier = Modifier.size(18.dp))
    }
}

@Composable
private fun PlaylistSortButton(sort: PlaylistSort, onSort: (PlaylistSort) -> Unit, onReorder: (Boolean) -> Unit) {
    var open by remember { mutableStateOf(false) }
    Box {
        SortLabel(
            text = sort.label,
            onClick = { open = true },
            modifier = Modifier.semantics { contentDescription = "歌单排序，当前${sort.label}" },
        )
        if (open) CloudySheet(onDismiss = { open = false }) {
            Column(Modifier.fillMaxWidth().verticalScroll(rememberScrollState()).padding(top = 4.dp, bottom = 14.dp)) {
                SortSheetHeader("歌单排序")
                PlaylistSort.entries.forEach { choice ->
                    SortRow(choice.label, choice == sort, onClick = {
                        open = false
                        if (choice != sort) onSort(choice)
                    })
                }
                SortDivider()
                SortActionRow("调整顺序") {
                    open = false
                    onSort(PlaylistSort.MANUAL)
                    onReorder(true)
                }
            }
        }
    }
}

@Composable
private fun PlaylistOrderRow(pl: PlaylistItem, reorder: ReorderState<PlaylistItem>, modifier: Modifier) {
    val c = CloudyTheme.colors
    Row(modifier.fillMaxWidth().heightIn(min = 64.dp).padding(start = 20.dp, end = 8.dp), verticalAlignment = Alignment.CenterVertically) {
        CoverArt(coverUri = pl.coverUri, size = 48.dp, cornerRadius = CloudyCorners.Small, seed = pl.id)
        Spacer(Modifier.width(12.dp))
        Text(pl.name, Modifier.weight(1f), fontSize = CloudyType.Body, color = c.inkPrimary, maxLines = 1, overflow = TextOverflow.Ellipsis)
        ReorderHandle(reorder, "pl_${pl.id}")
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
            .heightIn(min = 64.dp)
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
            .heightIn(min = 64.dp)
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
            CloudyMenuSheet(
                expanded = menu,
                onDismissRequest = { menu = false },
                header = {
                    Row(verticalAlignment = Alignment.CenterVertically) {
                        CoverArt(coverUri = pl.coverUri, size = 48.dp, cornerRadius = CloudyCorners.Small, seed = pl.id)
                        Spacer(Modifier.width(12.dp))
                        Column {
                            Text(
                                pl.name,
                                fontSize = 18.sp,
                                fontWeight = FontWeight.Bold,
                                color = c.inkPrimary,
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis,
                            )
                            Text("${pl.trackCount} 首", fontSize = CloudyType.Secondary, color = c.inkSecondary)
                        }
                    }
                },
            ) {
                // Tapping the whole row already opens the playlist (1 tap); no redundant 「打开歌单」 row here.
                if (onPinPlaylist != null) {
                    CloudyMenuItem(label = "固定到桌面", icon = CloudyIcons.PushPin, onClick = {
                        menu = false
                        onPinPlaylist(pl)
                    })
                }
                CloudyMenuItem(label = "重命名…", icon = CloudyIcons.Edit, onClick = {
                    menu = false
                    edit.renameTarget = pl
                    edit.renameText = pl.name
                })
                CloudyMenuItem(label = "删除歌单…", icon = CloudyIcons.Trash, isDanger = true, onClick = {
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
            title = "删除歌单「${pl.name}」？",
            subtitle = "歌单里的 ${pl.trackCount} 首歌仍保留在曲库中。",
            onDismissRequest = { edit.deleteTarget = null },
            confirmLabel = "删除",
            isDanger = true,
            onConfirm = {
                onDeletePlaylist(pl.id)
                edit.deleteTarget = null
            },
        ) {}
    }
}
