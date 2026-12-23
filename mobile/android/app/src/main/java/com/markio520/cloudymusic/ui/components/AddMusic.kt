package com.markio520.cloudymusic.ui.components

import androidx.compose.foundation.Canvas
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.IntrinsicSize
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.rounded.PlaylistPlay
import androidx.compose.material.icons.outlined.Folder
import androidx.compose.material.icons.rounded.Add
import androidx.compose.material.icons.rounded.ChevronRight
import androidx.compose.material.icons.rounded.Close
import androidx.compose.material.icons.rounded.CloudQueue
import androidx.compose.material.icons.rounded.MusicNote
import androidx.compose.material.icons.rounded.CenterFocusWeak
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.ModalBottomSheet
import androidx.compose.material3.Text
import androidx.compose.material3.rememberModalBottomSheetState
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.shadow
import androidx.compose.ui.geometry.CornerRadius
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.graphics.lerp
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.platform.LocalConfiguration
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.markio520.cloudymusic.ui.theme.CloudyTheme

@Composable
fun EmptyMusicLibrary(onAddMusic: () -> Unit, onOpenPrivateCloud: () -> Unit) {
    val c = CloudyTheme.colors
    Column(
        Modifier.fillMaxWidth().padding(
            horizontal = 20.dp,
            vertical = if (LocalConfiguration.current.screenHeightDp < 680) 10.dp else 40.dp,
        ),
        horizontalAlignment = Alignment.CenterHorizontally,
    ) {
        MusicFolder()
        Spacer(Modifier.height(18.dp))
        Text("纯净无损，离线即听", style = MaterialTheme.typography.headlineMedium, color = c.inkPrimary)
        Spacer(Modifier.height(6.dp))
        Text("本地音乐与私人云，一处随心管理", style = MaterialTheme.typography.bodyMedium, color = c.inkSecondary)
        Spacer(Modifier.height(22.dp))
        Row(
            Modifier.width(216.dp).heightIn(min = 48.dp)
                .shadow(10.dp, CircleShape, ambientColor = c.accent, spotColor = c.accent)
                .background(Brush.verticalGradient(listOf(lerp(c.accent, Color.White, 0.06f), c.accent)))
                .clickable(role = Role.Button, onClick = onAddMusic)
                .padding(vertical = 10.dp),
            horizontalArrangement = Arrangement.Center,
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Icon(Icons.Rounded.Add, null, Modifier.size(19.dp), tint = c.accentOnSolid)
            Spacer(Modifier.width(6.dp))
            Text("添加音乐", style = MaterialTheme.typography.titleMedium, color = c.accentOnSolid)
        }
        Spacer(Modifier.height(6.dp))
        Row(
            Modifier.heightIn(min = 48.dp).clip(CircleShape)
                .clickable(role = Role.Button, onClick = onOpenPrivateCloud).padding(horizontal = 14.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Icon(Icons.Rounded.CloudQueue, null, Modifier.size(16.dp), tint = c.inkSecondary)
            Spacer(Modifier.width(6.dp))
            Text("连接私人云", style = MaterialTheme.typography.bodyMedium, color = c.inkSecondary)
            Icon(Icons.Rounded.ChevronRight, null, Modifier.size(15.dp), tint = c.inkMuted)
        }
    }
}

@Composable
private fun MusicFolder() {
    val c = CloudyTheme.colors
    Box(Modifier.size(104.dp, 88.dp)) {
        Canvas(Modifier.matchParentSize()) {
            val light = lerp(c.background, c.accent, 0.16f)
            val edge = lerp(c.background, c.accent, 0.40f)
            val corner = CornerRadius(8.dp.toPx())
            val center = Offset(52.dp.toPx(), 37.dp.toPx())
            drawOval(
                Brush.horizontalGradient(listOf(Color.Transparent, c.accentGlow, Color.Transparent)),
                Offset(10.dp.toPx(), 74.dp.toPx()), Size(84.dp.toPx(), 9.dp.toPx()),
            )
            drawRoundRect(light, Offset(11.dp.toPx(), 13.dp.toPx()), Size(35.dp.toPx(), 24.dp.toPx()), corner)
            drawRoundRect(edge, Offset(11.dp.toPx(), 20.dp.toPx()), Size(82.dp.toPx(), 48.dp.toPx()), corner)
            drawCircle(Brush.radialGradient(listOf(c.accentBright, lerp(c.accent, Color.Black, 0.2f)), center, 28.dp.toPx()), 28.dp.toPx(), center)
            for (r in listOf(15, 21)) {
                drawCircle(Color.White.copy(alpha = 0.24f), r.dp.toPx(), center, style = Stroke(1.dp.toPx()))
            }
            drawCircle(light, 6.dp.toPx(), center)
            drawRoundRect(Brush.linearGradient(listOf(light, edge)), Offset(9.dp.toPx(), 26.dp.toPx()),
                Size(86.dp.toPx(), 46.dp.toPx()), corner)
            drawRoundRect(Color.White.copy(alpha = 0.52f), Offset(9.dp.toPx(), 26.dp.toPx()),
                Size(86.dp.toPx(), 46.dp.toPx()), corner, style = Stroke(1.dp.toPx()))
        }
        Icon(Icons.Rounded.MusicNote, null, Modifier.offset(39.dp, 36.dp).size(26.dp), tint = c.accent.copy(alpha = 0.70f))
        Icon(Icons.Rounded.MusicNote, null, Modifier.offset(77.dp, 1.dp).size(23.dp), tint = c.accent)
    }
}

@OptIn(ExperimentalMaterial3Api::class)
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
    val surface = if (c.isDark) Color(0xFF1C1C22) else Color.White
    val tile = lerp(surface, c.inkPrimary, if (c.isDark) 0.05f else 0.028f)
    val shape = RoundedCornerShape(16.dp)
    fun choose(action: () -> Unit) {
        onDismiss()
        action()
    }
    ModalBottomSheet(
        onDismissRequest = onDismiss,
        sheetState = rememberModalBottomSheetState(skipPartiallyExpanded = true),
        shape = RoundedCornerShape(topStart = 26.dp, topEnd = 26.dp),
        containerColor = surface,
        contentColor = c.inkPrimary,
        dragHandle = {
            Box(Modifier.padding(top = 12.dp, bottom = 4.dp).size(36.dp, 4.dp)
                .background(c.inkMuted.copy(alpha = 0.16f), CircleShape))
        },
    ) {
        Column(
            Modifier.fillMaxWidth().verticalScroll(rememberScrollState())
                .padding(start = 18.dp, end = 18.dp, bottom = 16.dp),
        ) {
            Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically) {
                Text("添加音乐到曲库", Modifier.weight(1f), fontSize = 16.sp, fontWeight = FontWeight.Bold)
                IconButton(onClick = onDismiss, modifier = Modifier.offset(x = 9.dp)) {
                    Icon(Icons.Rounded.Close, "关闭", Modifier.size(30.dp).background(c.hoverVeil, CircleShape)
                        .padding(6.dp), tint = c.inkSecondary)
                }
            }
            Spacer(Modifier.height(4.dp))
            Row(
                Modifier.fillMaxWidth().clip(shape).background(c.accent.copy(alpha = if (c.isDark) 0.10f else 0.045f))
                    .border(1.dp, c.accent.copy(alpha = 0.24f), shape)
                    .clickable(role = Role.Button) { choose(onScan) }.padding(15.dp),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Icon(Icons.Rounded.CenterFocusWeak, null, Modifier.size(38.dp).background(c.accent, RoundedCornerShape(12.dp))
                    .padding(9.dp), tint = c.accentOnSolid)
                Spacer(Modifier.width(12.dp))
                Column(Modifier.weight(1f)) {
                    Row(verticalAlignment = Alignment.CenterVertically) {
                        Text("扫描本机音乐", style = MaterialTheme.typography.titleMedium)
                        Spacer(Modifier.width(7.dp))
                        Text("推荐", style = MaterialTheme.typography.labelSmall, color = c.accent)
                    }
                    Text("查找本机音频文件", style = MaterialTheme.typography.labelMedium, color = c.inkSecondary)
                }
                Icon(Icons.Rounded.ChevronRight, null, Modifier.size(19.dp), tint = c.accent)
            }
            Spacer(Modifier.height(10.dp))
            Row(Modifier.height(IntrinsicSize.Min), horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                val card = Modifier.weight(1f).fillMaxHeight().clip(shape).background(tile).border(1.dp, c.hairline, shape)
                ImportChoice("选文件夹", "指定目录", Icons.Outlined.Folder, surface, card) { choose(onFolder) }
                ImportChoice("选歌曲", "可多选", Icons.Rounded.MusicNote, surface, card) { choose(onAudio) }
            }
            Spacer(Modifier.height(10.dp))
            Column(Modifier.fillMaxWidth().clip(shape).background(tile).border(1.dp, c.hairline, shape)) {
                ImportRow("导入歌单", "M3U / CSV 等", Icons.AutoMirrored.Rounded.PlaylistPlay, c.accent) { choose(onPlaylist) }
                HorizontalDivider(Modifier.padding(start = 42.dp), color = c.hairline)
                ImportRow("连接私人云", "扫码 / 配对码", Icons.Rounded.CloudQueue, c.inkSecondary) { choose(onCloud) }
            }
        }
    }
}

@Composable
private fun ImportChoice(title: String, detail: String, icon: ImageVector, surface: Color, modifier: Modifier, onClick: () -> Unit) {
    val c = CloudyTheme.colors
    Row(
        modifier.clickable(role = Role.Button, onClick = onClick).padding(horizontal = 10.dp, vertical = 13.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Icon(icon, null, Modifier.size(32.dp).background(surface, RoundedCornerShape(11.dp)).padding(8.dp), tint = c.accent)
        Spacer(Modifier.width(7.dp))
        Column {
            Text(title, fontSize = 13.sp, fontWeight = FontWeight.SemiBold)
            Text(detail, fontSize = 11.sp, color = c.inkSecondary)
        }
    }
}

@Composable
private fun ImportRow(title: String, detail: String, icon: ImageVector, tint: Color, onClick: () -> Unit) {
    val c = CloudyTheme.colors
    Row(
        Modifier.fillMaxWidth().heightIn(min = 48.dp).clickable(role = Role.Button, onClick = onClick)
            .padding(horizontal = 15.dp, vertical = 8.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Icon(icon, null, Modifier.size(18.dp), tint = tint)
        Spacer(Modifier.width(9.dp))
        Text(title, Modifier.weight(1f), fontSize = 13.sp)
        Text(detail, style = MaterialTheme.typography.labelMedium, color = c.inkSecondary)
    }
}
