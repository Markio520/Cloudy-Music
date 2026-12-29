package com.markio520.cloudymusic.ui.components

import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.Icon
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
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
    onPick: (PlaylistItem) -> Unit,
    onDismiss: () -> Unit,
) {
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
        SheetGroupDivider(first = true)
        LazyColumn(Modifier.weight(1f, fill = false), contentPadding = PaddingValues(bottom = 12.dp)) {
            item {
                PickRow(onClick = { creating = true }, enabled = true, leading = {
                    Box(
                        Modifier.size(48.dp).clip(RoundedCornerShape(CloudyCorners.Small)).background(c.accentSoft),
                        contentAlignment = Alignment.Center,
                    ) { Icon(CloudyIcons.Add, null, tint = c.accent, modifier = Modifier.size(22.dp)) }
                }) {
                    Text("新建歌单", fontSize = CloudyType.Body, fontWeight = FontWeight.SemiBold, color = c.accentInk)
                }
            }
            items(playlists, key = { it.id }) { pl ->
                val added = included?.contains(pl.id) == true
                PickRow(
                    onClick = { onPick(pl) }, enabled = included != null && !added,
                    leading = { CoverArt(coverUri = pl.coverUri, size = 48.dp, cornerRadius = CloudyCorners.Small, seed = pl.name) },
                    trailing = if (!added) null else ({
                        Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(4.dp)) {
                            Icon(CloudyIcons.Check, null, tint = c.inkMuted, modifier = Modifier.size(16.dp))
                            Text("已添加", fontSize = CloudyType.Secondary, color = c.inkMuted)
                        }
                    }),
                ) {
                    Column {
                        Text(
                            pl.name, fontSize = CloudyType.Body, color = if (added) c.inkMuted else c.inkPrimary,
                            maxLines = 1, overflow = TextOverflow.Ellipsis,
                        )
                        Text("${pl.trackCount} 首", fontSize = CloudyType.Small, color = if (added) c.inkMuted else c.inkSecondary)
                    }
                }
            }
        }
    }
}

@Composable
private fun PickRow(
    onClick: () -> Unit,
    enabled: Boolean,
    leading: @Composable () -> Unit,
    trailing: (@Composable () -> Unit)? = null,
    content: @Composable () -> Unit,
) {
    Row(
        Modifier.fillMaxWidth().heightIn(min = 64.dp).clickable(enabled = enabled, onClick = onClick)
            .padding(horizontal = 20.dp, vertical = 8.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        leading()
        Box(Modifier.weight(1f)) { content() }
        trailing?.invoke()
    }
}
