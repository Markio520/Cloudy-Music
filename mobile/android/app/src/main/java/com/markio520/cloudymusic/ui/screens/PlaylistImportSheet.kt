package com.markio520.cloudymusic.ui.screens

import androidx.compose.foundation.background
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import com.markio520.cloudymusic.data.playlistExtensions
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.BasicTextField
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.ui.Alignment
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.foundation.layout.heightIn
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.SolidColor
import androidx.compose.ui.platform.LocalClipboardManager
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.unit.dp
import com.markio520.cloudymusic.ui.components.CloudyDialog
import com.markio520.cloudymusic.ui.components.DesktopSegmentedControl
import com.markio520.cloudymusic.ui.theme.CloudyCorners
import com.markio520.cloudymusic.ui.theme.CloudyTheme
import com.markio520.cloudymusic.ui.theme.CloudyType

private val webLink = Regex("https?://", RegexOption.IGNORE_CASE)

/** Why pasted text gave no songs. A link is only recognised: reading what it points to needs that service. */
internal fun pastedImportError(text: String, parserError: String): String = when {
    webLink.containsMatchIn(text) -> "只认出了链接。读取链接里的歌单要连各家在线服务，这里做不到，请改贴歌名列表"
    else -> parserError.ifBlank { "没有认出歌曲，请每行写一首「歌名 - 歌手」" }
}

/** 导入歌单: paste a song list or share text, or choose a file. */
@Composable
internal fun PlaylistImportSheet(
    text: String,
    onTextChange: (String) -> Unit,
    onMatch: (String) -> Unit,
    onPickFile: () -> Unit,
    onDismiss: () -> Unit,
) {
    val c = CloudyTheme.colors
    val clipboard = LocalClipboardManager.current
    var paste by rememberSaveable { mutableStateOf(true) }
    var emptyClipboard by rememberSaveable { mutableStateOf(false) }
    CloudyDialog(
        title = "导入歌单",
        onDismissRequest = onDismiss,
        confirmLabel = if (paste) "匹配" else "选择文件",
        confirmEnabled = !paste || text.isNotBlank(),
        onConfirm = { if (paste) onMatch(text) else onPickFile() },
    ) {
        Column(Modifier.fillMaxWidth().verticalScroll(rememberScrollState())) {
            DesktopSegmentedControl(
                items = listOf(true to "粘贴文字", false to "从文件导入"),
                selected = paste,
                onSelect = { paste = it },
                fill = true,
            )
            Spacer(Modifier.height(12.dp))
            if (paste) {
                Box(
                    Modifier
                        .fillMaxWidth()
                        .height(180.dp)
                        .clip(RoundedCornerShape(CloudyCorners.Card))
                        .background(c.segTrack)
                        .padding(start = 14.dp, top = 14.dp, end = 14.dp),
                ) {
                    if (text.isEmpty()) {
                        Text("每行一首，例如：\n歌名 - 歌手\n也可以直接贴别的应用分享出来的歌单文字", fontSize = CloudyType.Body, color = c.inkMuted)
                    }
                    BasicTextField(
                        value = text,
                        onValueChange = { emptyClipboard = false; onTextChange(it) },
                        textStyle = MaterialTheme.typography.bodyLarge.copy(color = c.inkPrimary, fontSize = CloudyType.Body),
                        cursorBrush = SolidColor(c.accent),
                        modifier = Modifier.fillMaxSize().padding(bottom = 40.dp).semantics { contentDescription = "歌单文字" },
                    )
                    TextButton(
                        onClick = {
                            val copied = clipboard.getText()?.text.orEmpty()
                            emptyClipboard = copied.isBlank()
                            if (copied.isNotBlank()) onTextChange(copied)
                        },
                        modifier = Modifier.align(Alignment.BottomEnd).heightIn(min = 48.dp),
                    ) {
                        Text("从剪贴板粘贴", color = c.accentInk, fontSize = CloudyType.Value, fontWeight = FontWeight.SemiBold)
                    }
                }
                if (emptyClipboard) {
                    Text("剪贴板里没有文字", fontSize = CloudyType.Secondary, color = c.warn, modifier = Modifier.padding(top = 8.dp))
                }
            } else {
                Text("支持 " + playlistExtensions.joinToString("、") { it.uppercase() }, fontSize = CloudyType.Secondary, color = c.inkSecondary)
            }
        }
    }
}
