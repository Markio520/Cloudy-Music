package com.markio520.cloudymusic.ui.components

import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.platform.LocalConfiguration
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import com.markio520.cloudymusic.ui.theme.CloudyTheme
import com.markio520.cloudymusic.ui.theme.CloudyType

/**
 * Empty library (mock 29): 72dp accent-soft circle with a note, 18sp title, one line of help and a
 * single「添加音乐…」capsule that opens [AddMusicSheet] (which also offers 连接私人云).
 */
@Suppress("UNUSED_PARAMETER")
@Composable
fun EmptyMusicLibrary(onAddMusic: () -> Unit, onOpenPrivateCloud: () -> Unit) {
    val c = CloudyTheme.colors
    Column(
        Modifier.fillMaxWidth().padding(
            start = 32.dp,
            end = 32.dp,
            top = if (LocalConfiguration.current.screenHeightDp < 680) 24.dp else 112.dp,
            bottom = 24.dp,
        ),
        horizontalAlignment = Alignment.CenterHorizontally,
    ) {
        Box(
            Modifier.size(72.dp).clip(CircleShape).background(c.accentSoft),
            contentAlignment = Alignment.Center,
        ) {
            Icon(CloudyIcons.Note, contentDescription = null, tint = c.accent, modifier = Modifier.size(32.dp))
        }
        Spacer(Modifier.height(16.dp))
        Text("曲库还是空的", fontSize = CloudyType.DialogTitle, fontWeight = FontWeight.Bold, color = c.inkPrimary)
        Spacer(Modifier.height(6.dp))
        Text(
            "添加本地音乐，或连接私人云",
            fontSize = CloudyType.Value,
            color = c.inkPrimary,
            textAlign = TextAlign.Center,
        )
        Spacer(Modifier.height(20.dp))
        CloudyPrimaryButton(label = "添加音乐…", icon = CloudyIcons.Add, onClick = onAddMusic, modifier = Modifier.heightIn(min = 48.dp))
    }
}

/** 「添加音乐」sheet (mock 29): five 60dp rows with a 36dp round plain icon and a one-line hint. */
@Composable
fun AddMusicSheet(
    onDismiss: () -> Unit,
    onScan: () -> Unit,
    onFolder: () -> Unit,
    onAudio: () -> Unit,
    onPlaylist: () -> Unit,
    onCloud: () -> Unit,
) {
    val c = CloudyTheme.colors
    fun choose(action: () -> Unit) {
        onDismiss()
        action()
    }
    CloudySheet(onDismiss = onDismiss) {
        Column(Modifier.fillMaxWidth().verticalScroll(rememberScrollState()).padding(bottom = 20.dp)) {
            Text(
                "添加音乐",
                modifier = Modifier.padding(start = 24.dp, end = 24.dp, top = 14.dp, bottom = 8.dp),
                fontSize = CloudyType.DialogTitle,
                fontWeight = FontWeight.Bold,
                color = c.inkPrimary,
            )
            AddMusicRow("扫描本机音乐", "自动查找手机里的歌曲", CloudyIcons.Scan) { choose(onScan) }
            AddMusicRow("选择文件夹…", "只添加指定文件夹", CloudyIcons.Folder) { choose(onFolder) }
            AddMusicRow("选择歌曲…", "挑选单个文件", CloudyIcons.Note) { choose(onAudio) }
            AddMusicRow("导入歌单…", "M3U8 / CSV / JSON / TXT", CloudyIcons.PlaylistAdd) { choose(onPlaylist) }
            AddMusicRow("连接私人云…", "同步电脑上的收藏和歌单", CloudyIcons.Cloud) { choose(onCloud) }
        }
    }
}

@Composable
private fun AddMusicRow(title: String, detail: String, icon: ImageVector, onClick: () -> Unit) {
    val c = CloudyTheme.colors
    Row(
        Modifier.fillMaxWidth().heightIn(min = 60.dp).clickable(role = Role.Button, onClick = onClick).padding(horizontal = 24.dp, vertical = 8.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(14.dp),
    ) {
        Box(
            Modifier.size(36.dp).clip(CircleShape).background(c.hoverVeil.copy(alpha = if (c.isDark) 0.08f else 0.055f)),
            contentAlignment = Alignment.Center,
        ) {
            Icon(icon, contentDescription = null, tint = c.inkPrimary, modifier = Modifier.size(18.dp))
        }
        Column(Modifier.weight(1f)) {
            Text(title, fontSize = CloudyType.Body, color = c.inkPrimary)
            Text(detail, style = MaterialTheme.typography.bodyMedium, color = c.inkSecondary)
        }
    }
}
