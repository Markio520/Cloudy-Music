@file:OptIn(androidx.compose.foundation.layout.ExperimentalLayoutApi::class)

package com.markio520.cloudymusic.ui.screens

import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.rounded.Close
import androidx.compose.material.icons.rounded.DeleteOutline
import androidx.compose.material.icons.rounded.Key
import androidx.compose.material.icons.rounded.ToggleOff
import androidx.compose.material.icons.rounded.ToggleOn
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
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
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import com.markio520.cloudymusic.data.local.ScanConfig
import com.markio520.cloudymusic.data.local.ScanFolderEntry
import com.markio520.cloudymusic.data.local.ScanResultStats
import com.markio520.cloudymusic.ui.components.CloudyDialog
import com.markio520.cloudymusic.ui.components.CloudyDropdownMenu
import com.markio520.cloudymusic.ui.components.CloudyIcons
import com.markio520.cloudymusic.ui.components.CloudyMenuItem
import com.markio520.cloudymusic.ui.components.CloudyPrimaryButton
import com.markio520.cloudymusic.ui.components.CloudyTextField
import com.markio520.cloudymusic.ui.components.DesktopSegmentedControl
import com.markio520.cloudymusic.ui.components.GroupCard
import com.markio520.cloudymusic.ui.components.GroupHeader
import com.markio520.cloudymusic.ui.components.GroupNote
import com.markio520.cloudymusic.ui.components.GroupRow
import com.markio520.cloudymusic.ui.components.IconTile
import com.markio520.cloudymusic.ui.components.PageTitle
import com.markio520.cloudymusic.ui.components.PageTopBar
import com.markio520.cloudymusic.ui.components.PlainIconButton
import com.markio520.cloudymusic.ui.components.TopMistWash
import com.markio520.cloudymusic.ui.theme.CloudyTheme
import com.markio520.cloudymusic.ui.theme.CloudyType
import java.text.SimpleDateFormat
import java.util.Calendar
import java.util.Date
import java.util.Locale

/** 「忽略短于」segment: 不限 / 5 秒 / 30 秒, anything else shows as the custom option. */
private val DURATION_SEGMENTS = listOf(0, 5, 30)
private const val CUSTOM_DURATION = -1

/**
 * 本地与扫描 (mock 22):
 * - Status card (track / lossless counts, last scan) with 扫描新歌曲 (incremental) and 完整重新扫描
 * - 按文件夹浏览 entry (moved here from the library, decisions.md item 3)
 * - Authorized SAF scan folders: ⋮ menu to enable/disable, re-authorize or remove from the index only
 * - 过滤: minimum duration, excluded folder rules, 查重整理
 */
@Composable
fun ScanManageScreen(
    config: ScanConfig,
    isScanning: Boolean,
    onBack: () -> Unit,
    onAddScanFolder: () -> Unit,
    onToggleFolderEnabled: (ScanFolderEntry, Boolean) -> Unit,
    onRemoveScanFolder: (ScanFolderEntry) -> Unit,
    onReauthorizeFolder: (ScanFolderEntry) -> Unit,
    onAddExcludedFolder: (String) -> Unit,
    onRemoveExcludedFolder: (String) -> Unit,
    onChangeMinDurationSec: (Int) -> Unit,
    onRescanAll: () -> Unit,
    onIncrementalScan: () -> Unit,
    onBrowseFolders: (() -> Unit)? = null,
    trackCount: Int = 0,
    losslessCount: Int = 0,
    onOpenDuplicates: (() -> Unit)? = null,
) {
    val c = CloudyTheme.colors
    var pendingRemoveFolder by remember { mutableStateOf<ScanFolderEntry?>(null) }
    var showAddExcludedDialog by remember { mutableStateOf(false) }
    var excludedInput by remember { mutableStateOf("") }
    var showCustomDurationDialog by remember { mutableStateOf(false) }
    var customDurationInput by remember { mutableStateOf(config.minDurationSec.toString()) }
    var showExcluded by remember { mutableStateOf(false) }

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
            contentPadding = PaddingValues(bottom = 36.dp),
        ) {
            item(key = "head") {
                Column {
                    PageTopBar(onBack = onBack)
                    PageTitle("本地与扫描")
                }
            }

            // Status card
            item(key = "status") {
                GroupCard(modifier = Modifier.padding(top = 16.dp)) {
                    Column(Modifier.padding(16.dp)) {
                        Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(14.dp)) {
                            IconTile(CloudyIcons.Phone, c.accentSoft, size = 44.dp, iconSize = 22.dp, corner = 14.dp, tint = c.accent)
                            Column(Modifier.weight(1f)) {
                                Text(
                                    text = "%,d 首 · %,d 首无损".format(trackCount, losslessCount),
                                    fontSize = CloudyType.Section,
                                    fontWeight = FontWeight.Bold,
                                    color = c.inkPrimary,
                                )
                                Text(
                                    text = lastScanLine(config.lastStats),
                                    style = MaterialTheme.typography.bodyMedium,
                                    color = c.inkSecondary,
                                    maxLines = 1,
                                    overflow = TextOverflow.Ellipsis,
                                )
                            }
                        }
                        Row(
                            modifier = Modifier.padding(top = 14.dp),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(14.dp),
                        ) {
                            CloudyPrimaryButton(
                                label = if (isScanning) "扫描中…" else "扫描新歌曲",
                                icon = CloudyIcons.Refresh,
                                enabled = !isScanning,
                                onClick = onIncrementalScan,
                            )
                            Text(
                                text = "完整重新扫描",
                                modifier = Modifier
                                    .clip(CircleShape)
                                    .clickable(enabled = !isScanning, onClick = onRescanAll)
                                    .padding(vertical = 8.dp),
                                fontSize = CloudyType.Control,
                                fontWeight = FontWeight.SemiBold,
                                color = if (isScanning) c.inkMuted else c.accent,
                            )
                        }
                        config.lastStats?.let { stats ->
                            val details = scanDetails(stats)
                            if (details.isNotEmpty()) {
                                Text(
                                    text = details,
                                    modifier = Modifier.padding(top = 10.dp),
                                    style = MaterialTheme.typography.labelMedium,
                                    color = if (stats.invalidPermissionCount > 0) c.warn else c.inkMuted,
                                )
                            }
                        }
                    }
                }
            }

            if (onBrowseFolders != null) {
                item(key = "browse") {
                    GroupCard(modifier = Modifier.padding(top = 12.dp)) {
                        GroupRow(
                            title = "按文件夹浏览",
                            leading = { Icon(CloudyIcons.Folder, null, tint = c.inkSecondary, modifier = Modifier.size(22.dp)) },
                            value = "查看与播放",
                            onClick = onBrowseFolders,
                        )
                    }
                }
            }

            // Scanned folders
            item(key = "folders") {
                GroupHeader("扫描的文件夹")
                GroupCard {
                    config.folders.forEachIndexed { idx, entry ->
                        ScanFolderRow(
                            entry = entry,
                            divider = idx > 0,
                            onToggleEnabled = { onToggleFolderEnabled(entry, it) },
                            onReauthorize = { onReauthorizeFolder(entry) },
                            onRequestRemove = { pendingRemoveFolder = entry },
                        )
                    }
                    GroupRow(
                        title = "添加文件夹…",
                        titleColor = c.accent,
                        titleWeight = FontWeight.SemiBold,
                        leading = { Icon(CloudyIcons.Add, null, tint = c.accent, modifier = Modifier.size(22.dp)) },
                        chevron = false,
                        onClick = onAddScanFolder,
                        divider = config.folders.isNotEmpty(),
                    )
                }
                GroupNote("移除文件夹只会更新曲库，不会删除手机里的文件。")
            }

            // Filters
            item(key = "filters") {
                GroupHeader("过滤")
                GroupCard {
                    val current = config.minDurationSec
                    val customLabel = if (current !in DURATION_SEGMENTS) "$current 秒" else "自定义"
                    GroupRow(
                        title = "忽略短于",
                        trailing = {
                            DesktopSegmentedControl(
                                items = listOf(0 to "不限", 5 to "5 秒", 30 to "30 秒", CUSTOM_DURATION to customLabel),
                                selected = if (current in DURATION_SEGMENTS) current else CUSTOM_DURATION,
                                onSelect = { sec ->
                                    if (sec == CUSTOM_DURATION) {
                                        customDurationInput = current.toString()
                                        showCustomDurationDialog = true
                                    } else {
                                        onChangeMinDurationSec(sec)
                                    }
                                },
                            )
                        },
                    )
                    GroupRow(
                        title = "排除的文件夹",
                        value = "${config.excludedFolders.size} 个",
                        chevron = false,
                        onClick = { showExcluded = !showExcluded },
                        divider = true,
                        trailing = {
                            Icon(
                                if (showExcluded) CloudyIcons.ChevronDown else CloudyIcons.ChevronRight,
                                contentDescription = null,
                                tint = c.inkMuted,
                                modifier = Modifier.size(16.dp),
                            )
                        },
                    )
                    if (showExcluded) {
                        Column(Modifier.fillMaxWidth().padding(start = 16.dp, end = 16.dp, bottom = 12.dp)) {
                            Text(
                                text = "路径前缀或目录名匹配的文件夹（如 Recordings）会在扫描时跳过。",
                                style = MaterialTheme.typography.bodyMedium,
                                color = c.inkSecondary,
                            )
                            Spacer(Modifier.height(10.dp))
                            FlowRow(
                                horizontalArrangement = Arrangement.spacedBy(8.dp),
                                verticalArrangement = Arrangement.spacedBy(8.dp),
                            ) {
                                config.excludedFolders.sorted().forEach { rule ->
                                    ExcludedFolderChip(rule = rule, onRemove = { onRemoveExcludedFolder(rule) })
                                }
                                Text(
                                    text = "添加规则…",
                                    modifier = Modifier
                                        .clip(CircleShape)
                                        .clickable {
                                            excludedInput = ""
                                            showAddExcludedDialog = true
                                        }
                                        .padding(horizontal = 8.dp, vertical = 6.dp),
                                    fontSize = CloudyType.Control,
                                    fontWeight = FontWeight.SemiBold,
                                    color = c.accent,
                                )
                            }
                        }
                    }
                    if (onOpenDuplicates != null) {
                        GroupRow(title = "查重整理", onClick = onOpenDuplicates, divider = true)
                    }
                }
            }
        }
    }

    // Confirm remove scan folder dialog (re-emphasizing no file deletion)
    pendingRemoveFolder?.let { folder ->
        CloudyDialog(
            title = "移除「${folder.displayName}」？",
            subtitle = "只会停止扫描这个文件夹，并把其中的 ${folder.trackCount} 首歌从曲库索引移除；手机里的音频文件不会被删除，之后可以重新添加。",
            onDismissRequest = { pendingRemoveFolder = null },
            confirmLabel = "移除",
            isDanger = true,
            onConfirm = {
                onRemoveScanFolder(folder)
                pendingRemoveFolder = null
            },
        ) {}
    }

    // Add excluded folder rule dialog
    if (showAddExcludedDialog) {
        CloudyDialog(
            title = "添加排除目录",
            subtitle = "输入要跳过的目录名或相对路径（如 Alarms 或 Music/Temp）",
            onDismissRequest = { showAddExcludedDialog = false },
            confirmLabel = "添加",
            confirmEnabled = excludedInput.trim().isNotEmpty(),
            onConfirm = {
                onAddExcludedFolder(excludedInput.trim())
                showAddExcludedDialog = false
            },
        ) {
            CloudyTextField(
                value = excludedInput,
                onValueChange = { excludedInput = it },
                placeholder = "例如：Recordings 或 Music/Voice",
            )
        }
    }

    // Custom min duration dialog
    if (showCustomDurationDialog) {
        val parsedSec = customDurationInput.trim().toIntOrNull()
        CloudyDialog(
            title = "自定义最短时长",
            subtitle = "短于该时长的音频（如提示音、语音消息）不会进入曲库。单位为秒，0 表示不过滤。",
            onDismissRequest = { showCustomDurationDialog = false },
            confirmLabel = "保存",
            confirmEnabled = parsedSec != null && parsedSec >= 0,
            onConfirm = {
                parsedSec?.let { onChangeMinDurationSec(it) }
                showCustomDurationDialog = false
            },
        ) {
            CloudyTextField(
                value = customDurationInput,
                onValueChange = { input -> customDurationInput = input.filter { it.isDigit() } },
                placeholder = "例如：20",
                keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Number),
            )
        }
    }
}

/** "上次扫描 今天 09:12 · 新增 12 首". */
private fun lastScanLine(stats: ScanResultStats?): String {
    if (stats == null || stats.scannedAt <= 0L) return "还没有扫描记录"
    val now = Calendar.getInstance()
    val then = Calendar.getInstance().apply { timeInMillis = stats.scannedAt }
    val sameDay = now.get(Calendar.YEAR) == then.get(Calendar.YEAR) && now.get(Calendar.DAY_OF_YEAR) == then.get(Calendar.DAY_OF_YEAR)
    val time = if (sameDay) {
        "今天 " + SimpleDateFormat("HH:mm", Locale.getDefault()).format(Date(stats.scannedAt))
    } else {
        SimpleDateFormat("M月d日 HH:mm", Locale.getDefault()).format(Date(stats.scannedAt))
    }
    return "上次扫描 $time · 新增 ${stats.added} 首"
}

private fun scanDetails(stats: ScanResultStats): String = buildList {
    add("共发现 ${stats.totalFound}")
    if (stats.updated > 0) add("更新 ${stats.updated}")
    if (stats.skippedShort > 0) add("跳过过短 ${stats.skippedShort}")
    if (stats.skippedExcluded > 0) add("跳过排除 ${stats.skippedExcluded}")
    if (stats.invalidPermissionCount > 0) add("权限失效 ${stats.invalidPermissionCount}")
}.joinToString(" · ")

@Composable
private fun ScanFolderRow(
    entry: ScanFolderEntry,
    divider: Boolean,
    onToggleEnabled: (Boolean) -> Unit,
    onReauthorize: () -> Unit,
    onRequestRemove: () -> Unit,
) {
    val c = CloudyTheme.colors
    var menu by remember { mutableStateOf(false) }
    val status = buildList {
        add("${entry.trackCount} 首")
        if (!entry.enabled) add("已停用")
        if (!entry.permissionValid) add("权限失效，需重新授权")
    }.joinToString(" · ")
    GroupRow(
        title = entry.displayName,
        subtitle = status,
        subtitleColor = if (!entry.permissionValid) c.warn else c.inkSecondary,
        titleColor = if (entry.enabled) c.inkPrimary else c.inkSecondary,
        leading = { Icon(CloudyIcons.Folder, null, tint = c.inkSecondary, modifier = Modifier.size(22.dp)) },
        chevron = false,
        divider = divider,
        onClick = { menu = true },
        trailing = {
            Box {
                PlainIconButton(
                    icon = CloudyIcons.More,
                    contentDescription = "文件夹操作",
                    onClick = { menu = true },
                    tint = c.inkMuted,
                    iconSize = 18.dp,
                    modifier = Modifier.size(36.dp),
                )
                CloudyDropdownMenu(expanded = menu, onDismissRequest = { menu = false }) {
                    CloudyMenuItem(
                        label = if (entry.enabled) "停用扫描" else "启用扫描",
                        icon = if (entry.enabled) Icons.Rounded.ToggleOff else Icons.Rounded.ToggleOn,
                        onClick = { menu = false; onToggleEnabled(!entry.enabled) },
                    )
                    if (!entry.permissionValid) {
                        CloudyMenuItem(label = "重新授权…", icon = Icons.Rounded.Key, onClick = { menu = false; onReauthorize() })
                    }
                    CloudyMenuItem(
                        label = "移除…",
                        icon = Icons.Rounded.DeleteOutline,
                        isDanger = true,
                        onClick = { menu = false; onRequestRemove() },
                    )
                }
            }
        },
    )
}

@Composable
private fun ExcludedFolderChip(
    rule: String,
    onRemove: () -> Unit,
) {
    val c = CloudyTheme.colors
    Row(
        modifier = Modifier
            .clip(CircleShape)
            .background(c.hoverVeil.copy(alpha = if (c.isDark) 0.08f else 0.055f))
            .padding(start = 12.dp, end = 6.dp, top = 6.dp, bottom = 6.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Text(
            text = rule,
            fontSize = CloudyType.Secondary,
            color = c.inkPrimary,
            maxLines = 1,
            overflow = TextOverflow.Ellipsis,
        )
        Spacer(Modifier.width(4.dp))
        Box(
            modifier = Modifier
                .size(20.dp)
                .clip(CircleShape)
                .clickable(onClick = onRemove),
            contentAlignment = Alignment.Center,
        ) {
            Icon(
                imageVector = Icons.Rounded.Close,
                contentDescription = "移除排除目录 $rule",
                tint = c.inkMuted,
                modifier = Modifier.size(13.dp),
            )
        }
    }
}
