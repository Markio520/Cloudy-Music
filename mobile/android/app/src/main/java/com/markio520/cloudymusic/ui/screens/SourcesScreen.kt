package com.markio520.cloudymusic.ui.screens

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.automirrored.rounded.ArrowBack
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.rounded.DeleteOutline
import androidx.compose.material.icons.rounded.Extension
import androidx.compose.material.icons.rounded.FileOpen
import androidx.compose.material.icons.rounded.Link
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.draw.clip
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.markio520.cloudymusic.ui.components.CircularIconButton
import com.markio520.cloudymusic.ui.components.CloudyDialog
import com.markio520.cloudymusic.ui.components.CloudyPrimaryButton
import com.markio520.cloudymusic.ui.components.CloudySecondaryButton
import com.markio520.cloudymusic.ui.components.CloudySwitch
import com.markio520.cloudymusic.ui.components.CloudyTextField
import com.markio520.cloudymusic.ui.components.GlassCard
import com.markio520.cloudymusic.ui.components.TopMistWash
import com.markio520.cloudymusic.ui.MainUiState
import com.markio520.cloudymusic.ui.theme.CloudyCorners
import com.markio520.cloudymusic.ui.theme.CloudyTheme

@Composable
fun SourcesScreen(
    ui: MainUiState,
    onBack: () -> Unit,
    onImportSourceFile: () -> Unit,
    onPreviewSourceUrl: (String) -> Unit,
    onConfirmInstallSource: () -> Unit,
    onDismissSourcePreview: () -> Unit,
    onToggleSourcePack: (String, Boolean) -> Unit,
    onDeleteSourcePack: (String) -> Unit,
    onBrowseSources: (() -> Unit)? = null,
) {
    val c = CloudyTheme.colors
    var showUrlDialog by remember { mutableStateOf(false) }
    var urlInput by remember { mutableStateOf("https://") }
    var deletePackTarget by remember { mutableStateOf<Pair<String, String>?>(null) }

    Box(
        modifier = Modifier
            .fillMaxSize()
            .background(c.background),
    ) {
        TopMistWash()

        LazyColumn(
            modifier = Modifier
                .fillMaxSize()
                .statusBarsPadding()
                .navigationBarsPadding(),
            contentPadding = PaddingValues(start = 18.dp, end = 18.dp, top = 10.dp, bottom = 36.dp),
            verticalArrangement = Arrangement.spacedBy(14.dp),
        ) {
            item {
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    CircularIconButton(
                        icon = Icons.AutoMirrored.Rounded.ArrowBack,
                        contentDescription = "返回",
                        onClick = onBack,
                    )
                    Spacer(Modifier.width(12.dp))
                    Text(
                        text = "音源管理",
                        fontSize = 20.sp,
                        fontWeight = FontWeight.ExtraBold,
                        color = c.inkPrimary,
                    )
                }
            }

            if (onBrowseSources != null) {
                item {
                    LibraryBrowseEntry("按来源浏览", "按本机扫描、手动导入等来源查看歌曲", onBrowseSources)
                }
            }

            item {
                GlassCard(cornerRadius = CloudyCorners.Pane, padding = 16.dp) {
                    Row(verticalAlignment = Alignment.CenterVertically) {
                        Icon(Icons.Rounded.Extension, contentDescription = null, tint = c.emerald, modifier = Modifier.size(20.dp))
                        Spacer(Modifier.width(8.dp))
                        Text("已安装音源包 (${ui.sourcePacks.size})", style = MaterialTheme.typography.titleMedium, color = c.inkPrimary)
                    }
                    Spacer(Modifier.height(6.dp))
                    Text(
                        "请选择来自可信发布者的音源包。安装前会验证签名，手机端不支持脚本音源。",
                        style = MaterialTheme.typography.bodyMedium,
                        color = c.inkSecondary,
                    )
                    Spacer(Modifier.height(14.dp))
                    Row(horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                        CloudyPrimaryButton(
                            label = "导入本地包",
                            icon = Icons.Rounded.FileOpen,
                            enabled = !ui.isSourceBusy,
                            onClick = onImportSourceFile,
                            modifier = Modifier.weight(1f),
                        )
                        CloudySecondaryButton(
                            label = "订阅链接",
                            icon = Icons.Rounded.Link,
                            enabled = !ui.isSourceBusy,
                            onClick = { showUrlDialog = true },
                            modifier = Modifier.weight(1f),
                        )
                    }

                    if (ui.sourcePacks.isNotEmpty()) {
                        Spacer(Modifier.height(14.dp))
                        ui.sourcePacks.forEach { pack ->
                            Row(
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .padding(vertical = 5.dp)
                                    .clip(RoundedCornerShape(CloudyCorners.Card))
                                    .background(c.surfaceElevated)
                                    .padding(horizontal = 12.dp, vertical = 10.dp),
                                verticalAlignment = Alignment.CenterVertically,
                            ) {
                                Column(modifier = Modifier.weight(1f)) {
                                    Text(pack.name, style = MaterialTheme.typography.titleMedium, color = c.inkPrimary, maxLines = 1, overflow = TextOverflow.Ellipsis)
                                    Text(
                                        "v${pack.version} · ${pack.origin}",
                                        style = MaterialTheme.typography.labelMedium,
                                        color = c.inkSecondary,
                                        maxLines = 1,
                                        overflow = TextOverflow.Ellipsis,
                                    )
                                }
                                CloudySwitch(
                                    checked = pack.enabled,
                                    onCheckedChange = { onToggleSourcePack(pack.id, it) },
                                )
                                Spacer(Modifier.width(4.dp))
                                IconButton(onClick = { deletePackTarget = pack.id to pack.name }) {
                                    Icon(Icons.Rounded.DeleteOutline, contentDescription = "卸载", tint = c.danger, modifier = Modifier.size(20.dp))
                                }
                            }
                        }
                    }
                }
            }
        }
    }

    if (showUrlDialog) {
        CloudyDialog(
            title = "音源订阅链接",
            subtitle = "请输入以 https:// 开头的链接，安装前请核对发布者信息。",
            onDismissRequest = { showUrlDialog = false },
            confirmLabel = "验证并预览",
            onConfirm = {
                showUrlDialog = false
                onPreviewSourceUrl(urlInput.trim())
            },
        ) {
            CloudyTextField(
                value = urlInput,
                onValueChange = { urlInput = it },
                placeholder = "https://...",
            )
        }
    }

    deletePackTarget?.let { (packId, packName) ->
        CloudyDialog(
            title = "确认卸载音源包",
            onDismissRequest = { deletePackTarget = null },
            confirmLabel = "卸载",
            isDanger = true,
            onConfirm = {
                onDeleteSourcePack(packId)
                deletePackTarget = null
            },
        ) {
            Text(
                text = "确定卸载音源「$packName」吗？本地音乐与已同步歌单记录不受影响。",
                style = MaterialTheme.typography.bodyMedium,
                color = c.inkSecondary,
            )
        }
    }

    ui.sourcePreview?.let { preview ->
        CloudyDialog(
            title = "音源包签名校验通过",
            subtitle = "${preview.id} (v${preview.version})",
            onDismissRequest = onDismissSourcePreview,
            confirmLabel = "信任并安装",
            onConfirm = onConfirmInstallSource,
        ) {
            Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
                Text("来源：${preview.origin}", style = MaterialTheme.typography.bodyMedium, color = c.inkPrimary)
                Text("所需权限：${preview.permissions.joinToString("、")}", style = MaterialTheme.typography.bodyMedium, color = c.inkSecondary)
                Text("包含音源：${preview.sourceNames.joinToString("、")}", style = MaterialTheme.typography.bodyMedium, color = c.inkSecondary)
                Text(
                    "签名指纹：${preview.fingerprint}",
                    style = MaterialTheme.typography.labelMedium,
                    color = c.inkMuted,
                )
            }
        }
    }
}
