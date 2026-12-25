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
import androidx.compose.runtime.LaunchedEffect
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
import com.markio520.cloudymusic.ui.components.sideInsets
import com.markio520.cloudymusic.ui.theme.CloudyCorners
import com.markio520.cloudymusic.ui.theme.CloudyTheme
import com.markio520.cloudymusic.model.AudioQualityPreference
import com.markio520.cloudymusic.model.SearchScope
import com.markio520.cloudymusic.ui.components.CloudyMenuSheet
import com.markio520.cloudymusic.ui.components.CloudyIcons
import com.markio520.cloudymusic.ui.components.CloudyMenuItem
import com.markio520.cloudymusic.ui.components.DesktopSegmentedControl
import com.markio520.cloudymusic.ui.components.GroupCard
import com.markio520.cloudymusic.ui.components.GroupHeader
import com.markio520.cloudymusic.ui.components.GroupNote
import com.markio520.cloudymusic.ui.components.GroupRow
import com.markio520.cloudymusic.ui.components.IconTile
import com.markio520.cloudymusic.ui.components.PageTitle
import com.markio520.cloudymusic.ui.components.PageTopBar
import androidx.compose.ui.graphics.Color

/** Tile colours cycled over installed packs (mock 23). */
private val SourceTileColors = listOf(Color(0xFF3D7BD9), Color(0xFF2E9191), Color(0xFF7C5CD6), Color(0xFFD6608E), Color(0xFFE0A526))

/**
 * 音源管理 (mock 23): installed packs with switches (tap a row for 卸载…), import / subscribe rows,
 * 按来源浏览 (moved here from the library), and 搜索与播放 options.
 */
@Composable
fun SourcesScreen(
    ui: MainUiState,
    onBack: () -> Unit,
    onImportSourceFile: () -> Unit,
    onPreviewSourceUrl: (String) -> Unit,
    onConfirmInstallSource: () -> Unit,
    onDismissSourcePreview: () -> Unit,
    onRefreshStatus: () -> Unit,
    onToggleSourcePack: (String, Boolean) -> Unit,
    onDeleteSourcePack: (String) -> Unit,
    onBrowseSources: (() -> Unit)? = null,
    onSelectSearchScope: ((SearchScope) -> Unit)? = null,
    onSelectAudioQuality: ((AudioQualityPreference) -> Unit)? = null,
) {
    val c = CloudyTheme.colors
    var showUrlDialog by remember { mutableStateOf(false) }
    var urlInput by remember { mutableStateOf("https://") }
    var deletePackTarget by remember { mutableStateOf<Pair<String, String>?>(null) }
    var scopeMenu by remember { mutableStateOf(false) }

    LaunchedEffect(ui.sourcePacks) { onRefreshStatus() }

    Box(
        modifier = Modifier
            .fillMaxSize()
            .background(c.background),
    ) {
        TopMistWash()

        LazyColumn(
            modifier = Modifier
                .fillMaxSize()
                .statusBarsPadding().sideInsets()
                .navigationBarsPadding(),
            contentPadding = PaddingValues(bottom = 36.dp),
        ) {
            item(key = "head") {
                Column {
                    PageTopBar(onBack = onBack)
                    PageTitle("音源管理", subtitle = "只用于搜索与播放在线歌曲，本地播放不受影响")
                }
            }

            item(key = "installed") {
                GroupHeader("已安装 · ${ui.sourcePacks.size}")
                GroupCard {
                    ui.sourcePacks.forEachIndexed { idx, pack ->
                        var menu by remember(pack.id) { mutableStateOf(false) }
                        Box {
                            GroupRow(
                                title = pack.name,
                                subtitle = if (pack.enabled && pack.id in ui.unavailableSourcePacks) "暂时不可用 · v${pack.version}" else "v${pack.version} · ${pack.origin}",
                                leading = {
                                    IconTile(
                                        icon = CloudyIcons.Globe,
                                        background = if (pack.enabled) SourceTileColors[idx % SourceTileColors.size] else Color(0xFF8E8E93),
                                    )
                                },
                                chevron = false,
                                divider = idx > 0,
                                onClick = { menu = true },
                                trailing = {
                                    CloudySwitch(checked = pack.enabled, onCheckedChange = { onToggleSourcePack(pack.id, it) })
                                },
                            )
                            CloudyMenuSheet(expanded = menu, onDismissRequest = { menu = false }) {
                                CloudyMenuItem(
                                    label = if (pack.enabled) "停用" else "启用",
                                    icon = CloudyIcons.Globe,
                                    onClick = { menu = false; onToggleSourcePack(pack.id, !pack.enabled) },
                                )
                                CloudyMenuItem(
                                    label = "卸载…",
                                    icon = CloudyIcons.Trash,
                                    isDanger = true,
                                    onClick = { menu = false; deletePackTarget = pack.id to pack.name },
                                )
                            }
                        }
                    }
                    GroupRow(
                        title = "导入音源包…",
                        titleColor = if (ui.isSourceBusy) c.inkMuted else c.accent,
                        titleWeight = FontWeight.SemiBold,
                        leading = { Icon(CloudyIcons.Add, null, tint = c.accent, modifier = Modifier.size(22.dp)) },
                        chevron = false,
                        enabled = !ui.isSourceBusy,
                        onClick = onImportSourceFile,
                        divider = ui.sourcePacks.isNotEmpty(),
                    )
                    GroupRow(
                        title = "添加订阅链接…",
                        titleColor = if (ui.isSourceBusy) c.inkMuted else c.accent,
                        titleWeight = FontWeight.SemiBold,
                        leading = { Icon(CloudyIcons.Link, null, tint = c.accent, modifier = Modifier.size(22.dp)) },
                        chevron = false,
                        enabled = !ui.isSourceBusy,
                        onClick = { showUrlDialog = true },
                        divider = true,
                    )
                }
            }

            if (onBrowseSources != null || onSelectSearchScope != null || onSelectAudioQuality != null) {
                item(key = "search") {
                    GroupHeader("搜索与播放")
                    GroupCard {
                        var first = true
                        if (onSelectSearchScope != null) {
                            Box {
                                GroupRow(
                                    title = "搜索范围",
                                    value = ui.searchScope.label,
                                    chevron = false,
                                    onClick = { scopeMenu = true },
                                    trailing = {
                                        Icon(CloudyIcons.ChevronDown, contentDescription = null, tint = c.inkMuted, modifier = Modifier.size(16.dp))
                                    },
                                )
                                CloudyMenuSheet(expanded = scopeMenu, onDismissRequest = { scopeMenu = false }) {
                                    SearchScope.entries.forEach { scope ->
                                        CloudyMenuItem(
                                            label = scope.label,
                                            icon = CloudyIcons.Search,
                                            selected = ui.searchScope == scope,
                                            onClick = { scopeMenu = false; onSelectSearchScope(scope) },
                                        )
                                    }
                                }
                            }
                            first = false
                        }
                        if (onSelectAudioQuality != null) {
                            GroupRow(
                                title = "在线音质",
                                divider = !first,
                                trailing = {
                                    DesktopSegmentedControl(
                                        items = listOf(
                                            AudioQualityPreference.LOSSLESS_FIRST to "无损优先",
                                            AudioQualityPreference.HIGH_QUALITY to "高品质",
                                        ),
                                        selected = ui.audioQuality,
                                        onSelect = onSelectAudioQuality,
                                    )
                                },
                            )
                            first = false
                        }
                        if (onBrowseSources != null) {
                            GroupRow(title = "按来源浏览歌曲", value = "本机 · 导入", onClick = onBrowseSources, divider = !first)
                        }
                    }
                    GroupNote("只支持通过签名校验的声明式音源。实际音质取决于音源。")
                }
            }
        }
    }

    if (showUrlDialog) {
        CloudyDialog(
            title = "音源订阅链接",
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
            title = "卸载「$packName」？",
            subtitle = "本地音乐不受影响。",
            onDismissRequest = { deletePackTarget = null },
            confirmLabel = "卸载",
            isDanger = true,
            onConfirm = {
                onDeleteSourcePack(packId)
                deletePackTarget = null
            },
        ) {}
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
                Text("包含音源：${preview.children.joinToString("、") { it.name }}", style = MaterialTheme.typography.bodyMedium, color = c.inkSecondary)
                Text(
                    "签名指纹：${preview.fingerprint}",
                    style = MaterialTheme.typography.labelMedium,
                    color = c.inkMuted,
                )
            }
        }
    }
}
