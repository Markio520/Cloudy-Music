package com.markio520.cloudymusic.ui.screens

import androidx.compose.foundation.background
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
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
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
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

/** Local syntax feedback. The shared core still checks network destinations and signatures. */
internal fun validSourceSubscription(input: String): Boolean {
    val raw = input.trim()
    if (raw.length > 2048 || raw.toByteArray().size > 2048) return false
    val uri = runCatching { java.net.URI(raw) }.getOrNull() ?: return false
    val host = uri.host ?: return false
    if (uri.userInfo != null || uri.query != null || uri.fragment != null || uri.rawAuthority.endsWith(':')) return false
    if (uri.port != -1 && uri.port !in 1..65535) return false
    if (uri.path.split('/').contains("..") || uri.path.any { it == '\\' || it == '%' || it.isISOControl() }) return false
    if (uri.scheme.equals("https", ignoreCase = true)) return true
    if (!uri.scheme.equals("http", ignoreCase = true)) return false
    return host.equals("localhost", ignoreCase = true) || host == "[::1]" || host == "[0:0:0:0:0:0:0:1]" ||
        (host.startsWith("127.") && host.split('.').let { parts -> parts.size == 4 && parts.all { it.toIntOrNull() in 0..255 } })
}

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
    onHint: (String) -> Unit = {},
) {
    val c = CloudyTheme.colors
    var showUrlDialog by rememberSaveable { mutableStateOf(false) }
    var urlInput by remember { mutableStateOf("") }
    val busyHint = "正在处理音源包，请稍候"
    var deletePackTarget by rememberSaveable { mutableStateOf<Pair<String, String>?>(null) }
    var scopeMenu by remember { mutableStateOf(false) }

    LaunchedEffect(ui.sourcePacks) { onRefreshStatus() }

    com.markio520.cloudymusic.ui.components.CloudyRefresh(
        refreshing = ui.checkingSources,
        onRefresh = onRefreshStatus,
        enabled = !ui.isSourceBusy,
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
                    if (ui.isSourceBusy) {
                        androidx.compose.material3.LinearProgressIndicator(
                            modifier = Modifier.padding(horizontal = 20.dp, vertical = 8.dp).fillMaxWidth(), color = c.accent,
                        )
                        GroupNote(if (ui.sourcePreview == null) "正在验证音源包…" else "正在安装音源包…")
                    }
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
                                onClick = { if (ui.isSourceBusy) onHint(busyHint) else menu = true },
                                trailing = {
                                    Row(verticalAlignment = Alignment.CenterVertically) {
                                        Icon(CloudyIcons.MoreV, "更多操作", tint = c.inkSecondary, modifier = Modifier.size(18.dp))
                                        Spacer(Modifier.width(8.dp))
                                        CloudySwitch(checked = pack.enabled, onCheckedChange = {
                                            if (ui.isSourceBusy) onHint(busyHint) else onToggleSourcePack(pack.id, it)
                                        })
                                    }
                                },
                            )
                            CloudyMenuSheet(expanded = menu, onDismissRequest = { menu = false }, title = "音源操作") {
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
                        titleColor = if (ui.isSourceBusy) c.inkMuted else c.accentInk,
                        titleWeight = FontWeight.SemiBold,
                        leading = { Icon(CloudyIcons.Add, null, tint = c.accent, modifier = Modifier.size(22.dp)) },
                        chevron = false,
                        onClick = { if (ui.isSourceBusy) onHint(busyHint) else onImportSourceFile() },
                        divider = ui.sourcePacks.isNotEmpty(),
                    )
                    GroupRow(
                        title = "添加订阅链接…",
                        titleColor = if (ui.isSourceBusy) c.inkMuted else c.accentInk,
                        titleWeight = FontWeight.SemiBold,
                        leading = { Icon(CloudyIcons.Link, null, tint = c.accent, modifier = Modifier.size(22.dp)) },
                        chevron = false,
                        onClick = { if (ui.isSourceBusy) onHint(busyHint) else showUrlDialog = true },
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
                                CloudyMenuSheet(expanded = scopeMenu, onDismissRequest = { scopeMenu = false }, title = "适用范围") {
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
                                            AudioQualityPreference.HIRES_FIRST to "Hi-Res",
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
        val valid = remember(urlInput) { validSourceSubscription(urlInput) }
        CloudyDialog(
            title = "音源订阅链接",
            onDismissRequest = { showUrlDialog = false },
            confirmLabel = "验证并预览",
            confirmEnabled = valid && !ui.isSourceBusy,
            onConfirm = {
                showUrlDialog = false
                onPreviewSourceUrl(urlInput.trim())
            },
        ) {
            Column(Modifier.verticalScroll(rememberScrollState()), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                CloudyTextField(
                    value = urlInput, onValueChange = { urlInput = it }, placeholder = "https://…",
                    keyboardOptions = androidx.compose.foundation.text.KeyboardOptions(keyboardType = androidx.compose.ui.text.input.KeyboardType.Uri),
                )
                if (urlInput.isNotBlank() && !valid) Text(
                    "请用完整的 HTTPS 地址或本机回环 HTTP 地址，去掉账号、参数和片段。",
                    color = c.dangerInk, style = MaterialTheme.typography.bodyMedium,
                )
            }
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
            confirmLabel = if (ui.isSourceBusy) "安装中…" else "信任并安装",
            confirmEnabled = !ui.isSourceBusy,
            canDismiss = { !ui.isSourceBusy },
            dismissLabel = if (ui.isSourceBusy) null else "取消",
            onConfirm = onConfirmInstallSource,
        ) {
            Column(Modifier.verticalScroll(rememberScrollState()), verticalArrangement = Arrangement.spacedBy(6.dp)) {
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
