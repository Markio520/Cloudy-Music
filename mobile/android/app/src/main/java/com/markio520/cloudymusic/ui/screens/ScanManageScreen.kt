@file:OptIn(androidx.compose.foundation.layout.ExperimentalLayoutApi::class)

package com.markio520.cloudymusic.ui.screens

import androidx.compose.foundation.background
import androidx.compose.foundation.border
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
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.rounded.ArrowBack
import androidx.compose.material.icons.rounded.Add
import androidx.compose.material.icons.rounded.Block
import androidx.compose.material.icons.rounded.Close
import androidx.compose.material.icons.rounded.DeleteOutline
import androidx.compose.material.icons.rounded.FolderOpen
import androidx.compose.material.icons.rounded.Info
import androidx.compose.material.icons.rounded.Refresh
import androidx.compose.material.icons.rounded.Sync
import androidx.compose.material.icons.rounded.Timer
import androidx.compose.material.icons.rounded.WarningAmber
import androidx.compose.material3.HorizontalDivider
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
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.markio520.cloudymusic.data.local.ScanConfig
import com.markio520.cloudymusic.data.local.ScanFolderEntry
import com.markio520.cloudymusic.data.local.ScanResultStats
import com.markio520.cloudymusic.ui.components.CircularIconButton
import com.markio520.cloudymusic.ui.components.CloudyDialog
import com.markio520.cloudymusic.ui.components.CloudyPrimaryButton
import com.markio520.cloudymusic.ui.components.CloudySecondaryButton
import com.markio520.cloudymusic.ui.components.CloudySwitch
import com.markio520.cloudymusic.ui.components.CloudyTextField
import com.markio520.cloudymusic.ui.components.GlassCard
import com.markio520.cloudymusic.ui.components.TopMistWash
import com.markio520.cloudymusic.ui.theme.CloudyCorners
import com.markio520.cloudymusic.ui.theme.CloudyTheme
import java.text.SimpleDateFormat
import java.util.Date
import java.util.Locale

private val DURATION_PRESETS = listOf(0, 5, 15, 30, 60)

/**
 * L02 Local Scan Management Screen:
 * - Authorized SAF scan folders (add, enable/disable, remove from index only, reauthorize expired permission)
 * - Excluded folder rules (add / remove)
 * - Minimum audio duration filter (0 / 5 / 15 / 30 / 60s + custom)
 * - Full rescan & incremental scan triggers + last scan statistics summary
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
) {
    val c = CloudyTheme.colors
    var pendingRemoveFolder by remember { mutableStateOf<ScanFolderEntry?>(null) }
    var showAddExcludedDialog by remember { mutableStateOf(false) }
    var excludedInput by remember { mutableStateOf("") }
    var showCustomDurationDialog by remember { mutableStateOf(false) }
    var customDurationInput by remember { mutableStateOf(config.minDurationSec.toString()) }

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
            verticalArrangement = Arrangement.spacedBy(12.dp),
        ) {
            // Header
            item {
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .padding(bottom = 4.dp),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    CircularIconButton(
                        icon = Icons.AutoMirrored.Rounded.ArrowBack,
                        contentDescription = "返回",
                        onClick = onBack,
                    )
                    Spacer(Modifier.width(12.dp))
                    Text(
                        text = "扫描管理",
                        style = MaterialTheme.typography.headlineMedium,
                        color = c.inkPrimary,
                    )
                }
            }

            if (onBrowseFolders != null) {
                item {
                    LibraryBrowseEntry("按文件夹浏览", "按存储目录查看与播放本地歌曲", onBrowseFolders)
                }
            }

            // Scan Triggers & Last Stats Summary
            item {
                GlassCard(
                    modifier = Modifier.fillMaxWidth(),
                    cornerRadius = CloudyCorners.Pane,
                    padding = 16.dp,
                ) {
                    Text(
                        text = "曲库扫描",
                        fontSize = 15.sp,
                        fontWeight = FontWeight.Bold,
                        color = c.inkPrimary,
                    )
                    Spacer(Modifier.height(4.dp))
                    Text(
                        text = "增量扫描仅处理新增或变更曲目；重新扫描会完整刷新全部已启用目录。",
                        style = MaterialTheme.typography.bodyMedium,
                        color = c.inkSecondary,
                    )
                    Spacer(Modifier.height(14.dp))
                    Row(
                        modifier = Modifier.fillMaxWidth(),
                        horizontalArrangement = Arrangement.spacedBy(10.dp),
                    ) {
                        CloudyPrimaryButton(
                            label = if (isScanning) "扫描中…" else "重新扫描",
                            icon = Icons.Rounded.Refresh,
                            enabled = !isScanning,
                            onClick = onRescanAll,
                            modifier = Modifier.weight(1f),
                        )
                        CloudySecondaryButton(
                            label = "增量扫描",
                            icon = Icons.Rounded.Sync,
                            enabled = !isScanning,
                            onClick = onIncrementalScan,
                            modifier = Modifier.weight(1f),
                        )
                    }

                    config.lastStats?.let { stats ->
                        Spacer(Modifier.height(14.dp))
                        HorizontalDivider(color = c.hairline, thickness = 0.75.dp)
                        Spacer(Modifier.height(12.dp))
                        LastScanStatsBlock(stats = stats)
                    }
                }
            }

            // Authorized Scan Folders
            item {
                GlassCard(
                    modifier = Modifier.fillMaxWidth(),
                    cornerRadius = CloudyCorners.Pane,
                    padding = 16.dp,
                ) {
                    Row(
                        modifier = Modifier.fillMaxWidth(),
                        horizontalArrangement = Arrangement.SpaceBetween,
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        Row(verticalAlignment = Alignment.CenterVertically) {
                            Icon(
                                imageVector = Icons.Rounded.FolderOpen,
                                contentDescription = null,
                                tint = c.accent,
                                modifier = Modifier.size(18.dp),
                            )
                            Spacer(Modifier.width(8.dp))
                            Text(
                                text = "已授权扫描目录",
                                fontSize = 15.sp,
                                fontWeight = FontWeight.Bold,
                                color = c.inkPrimary,
                            )
                        }
                        CloudySecondaryButton(
                            label = "添加目录",
                            icon = Icons.Rounded.Add,
                            onClick = onAddScanFolder,
                        )
                    }

                    Spacer(Modifier.height(10.dp))

                    // Explicit safety guarantee banner
                    Row(
                        modifier = Modifier
                            .fillMaxWidth()
                            .clip(RoundedCornerShape(12.dp))
                            .background(c.tileBlue)
                            .padding(horizontal = 12.dp, vertical = 9.dp),
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        Icon(
                            imageVector = Icons.Rounded.Info,
                            contentDescription = null,
                            tint = c.accent,
                            modifier = Modifier.size(16.dp),
                        )
                        Spacer(Modifier.width(8.dp))
                        Text(
                            text = "移除扫描目录仅从授权列表与曲库索引中移除，绝不会删除您设备中的原始音乐文件。",
                            fontSize = 12.sp,
                            lineHeight = 17.sp,
                            color = c.inkPrimary,
                        )
                    }

                    Spacer(Modifier.height(12.dp))

                    if (config.folders.isEmpty()) {
                        Text(
                            text = "暂未添加自定义扫描目录。点击右上角「添加目录」授权本地文件夹。",
                            style = MaterialTheme.typography.bodyMedium,
                            color = c.inkSecondary,
                            modifier = Modifier.padding(vertical = 6.dp),
                        )
                    } else {
                        Column(verticalArrangement = Arrangement.spacedBy(10.dp)) {
                            config.folders.forEachIndexed { idx, entry ->
                                if (idx > 0) {
                                    HorizontalDivider(color = c.hairline, thickness = 0.6.dp)
                                }
                                ScanFolderRow(
                                    entry = entry,
                                    onToggleEnabled = { onToggleFolderEnabled(entry, it) },
                                    onReauthorize = { onReauthorizeFolder(entry) },
                                    onRequestRemove = { pendingRemoveFolder = entry },
                                )
                            }
                        }
                    }
                }
            }

            // Excluded Folders
            item {
                GlassCard(
                    modifier = Modifier.fillMaxWidth(),
                    cornerRadius = CloudyCorners.Pane,
                    padding = 16.dp,
                ) {
                    Row(
                        modifier = Modifier.fillMaxWidth(),
                        horizontalArrangement = Arrangement.SpaceBetween,
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        Row(verticalAlignment = Alignment.CenterVertically) {
                            Icon(
                                imageVector = Icons.Rounded.Block,
                                contentDescription = null,
                                tint = c.warn,
                                modifier = Modifier.size(18.dp),
                            )
                            Spacer(Modifier.width(8.dp))
                            Text(
                                text = "排除目录",
                                fontSize = 15.sp,
                                fontWeight = FontWeight.Bold,
                                color = c.inkPrimary,
                            )
                        }
                        CloudySecondaryButton(
                            label = "添加规则",
                            icon = Icons.Rounded.Add,
                            onClick = {
                                excludedInput = ""
                                showAddExcludedDialog = true
                            },
                        )
                    }
                    Spacer(Modifier.height(6.dp))
                    Text(
                        text = "匹配路径前缀或目录名的文件夹（如 Recordings、Notifications）将在扫描时自动跳过。",
                        style = MaterialTheme.typography.bodyMedium,
                        color = c.inkSecondary,
                    )
                    Spacer(Modifier.height(12.dp))
                    if (config.excludedFolders.isEmpty()) {
                        Text(
                            text = "暂无排除目录",
                            style = MaterialTheme.typography.bodyMedium,
                            color = c.inkMuted,
                        )
                    } else {
                        FlowRow(
                            horizontalArrangement = Arrangement.spacedBy(8.dp),
                            verticalArrangement = Arrangement.spacedBy(8.dp),
                        ) {
                            config.excludedFolders.sorted().forEach { rule ->
                                ExcludedFolderChip(
                                    rule = rule,
                                    onRemove = { onRemoveExcludedFolder(rule) },
                                )
                            }
                        }
                    }
                }
            }

            // Minimum Audio Duration
            item {
                GlassCard(
                    modifier = Modifier.fillMaxWidth(),
                    cornerRadius = CloudyCorners.Pane,
                    padding = 16.dp,
                ) {
                    Row(verticalAlignment = Alignment.CenterVertically) {
                        Icon(
                            imageVector = Icons.Rounded.Timer,
                            contentDescription = null,
                            tint = c.accent,
                            modifier = Modifier.size(18.dp),
                        )
                        Spacer(Modifier.width(8.dp))
                        Text(
                            text = "最短音频时长",
                            fontSize = 15.sp,
                            fontWeight = FontWeight.Bold,
                            color = c.inkPrimary,
                        )
                        Spacer(Modifier.weight(1f))
                        Text(
                            text = if (config.minDurationSec <= 0) "不限" else "${config.minDurationSec} 秒",
                            style = MaterialTheme.typography.labelMedium,
                            color = c.accent,
                        )
                    }
                    Spacer(Modifier.height(6.dp))
                    Text(
                        text = "短于该时长的音频（如系统提示音、语音消息）将在扫描时自动过滤。",
                        style = MaterialTheme.typography.bodyMedium,
                        color = c.inkSecondary,
                    )
                    Spacer(Modifier.height(12.dp))
                    FlowRow(
                        horizontalArrangement = Arrangement.spacedBy(8.dp),
                        verticalArrangement = Arrangement.spacedBy(8.dp),
                    ) {
                        DURATION_PRESETS.forEach { sec ->
                            val selected = config.minDurationSec == sec
                            DurationOptionChip(
                                label = if (sec == 0) "不限" else "${sec}秒",
                                selected = selected,
                                onClick = { onChangeMinDurationSec(sec) },
                            )
                        }
                        val isCustom = config.minDurationSec !in DURATION_PRESETS
                        DurationOptionChip(
                            label = if (isCustom) "自定义 (${config.minDurationSec}秒)" else "自定义",
                            selected = isCustom,
                            onClick = {
                                customDurationInput = config.minDurationSec.toString()
                                showCustomDurationDialog = true
                            },
                        )
                    }
                }
            }
        }
    }

    // Confirm remove scan folder dialog (re-emphasizing no file deletion)
    pendingRemoveFolder?.let { folder ->
        CloudyDialog(
            title = "移除扫描目录",
            subtitle = "确定要从扫描列表移除「${folder.displayName}」吗？",
            onDismissRequest = { pendingRemoveFolder = null },
            confirmLabel = "仅移除索引",
            isDanger = true,
            onConfirm = {
                onRemoveScanFolder(folder)
                pendingRemoveFolder = null
            },
        ) {
            Text(
                text = "此操作只会取消该目录的自动扫描并从曲库索引移除相关条目，绝不会删除您设备中的任何原始音频文件。",
                style = MaterialTheme.typography.bodyMedium,
                color = c.inkSecondary,
            )
        }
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
            subtitle = "请输入过滤阈值（单位：秒，输入 0 表示不过滤）",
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

@Composable
private fun ScanFolderRow(
    entry: ScanFolderEntry,
    onToggleEnabled: (Boolean) -> Unit,
    onReauthorize: () -> Unit,
    onRequestRemove: () -> Unit,
) {
    val c = CloudyTheme.colors
    Column(
        modifier = Modifier
            .fillMaxWidth()
            .padding(vertical = 4.dp),
    ) {
        Row(
            modifier = Modifier.fillMaxWidth(),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Column(modifier = Modifier.weight(1f)) {
                Row(verticalAlignment = Alignment.CenterVertically) {
                    Text(
                        text = entry.displayName,
                        style = MaterialTheme.typography.titleMedium,
                        color = c.inkPrimary,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                        modifier = Modifier.weight(1f, fill = false),
                    )
                    if (!entry.permissionValid) {
                        Spacer(Modifier.width(6.dp))
                        Row(
                            modifier = Modifier
                                .clip(CircleShape)
                                .background(c.warn.copy(alpha = 0.16f))
                                .padding(horizontal = 7.dp, vertical = 2.dp),
                            verticalAlignment = Alignment.CenterVertically,
                        ) {
                            Icon(
                                imageVector = Icons.Rounded.WarningAmber,
                                contentDescription = null,
                                tint = c.warn,
                                modifier = Modifier.size(12.dp),
                            )
                            Spacer(Modifier.width(3.dp))
                            Text(
                                text = "权限失效",
                                fontSize = 10.sp,
                                fontWeight = FontWeight.Bold,
                                color = c.warn,
                            )
                        }
                    }
                }
                Spacer(Modifier.height(2.dp))
                Text(
                    text = "${entry.trackCount} 首歌曲",
                    style = MaterialTheme.typography.labelMedium,
                    color = c.inkSecondary,
                )
            }
            Spacer(Modifier.width(8.dp))
            CloudySwitch(
                checked = entry.enabled,
                onCheckedChange = onToggleEnabled,
            )
            Spacer(Modifier.width(4.dp))
            IconButton(
                onClick = onRequestRemove,
                modifier = Modifier.size(34.dp),
            ) {
                Icon(
                    imageVector = Icons.Rounded.DeleteOutline,
                    contentDescription = "移除扫描目录",
                    tint = c.danger,
                    modifier = Modifier.size(19.dp),
                )
            }
        }
        if (!entry.permissionValid) {
            Spacer(Modifier.height(8.dp))
            Row(
                modifier = Modifier.fillMaxWidth(),
                horizontalArrangement = Arrangement.SpaceBetween,
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Text(
                    text = "系统已回收该目录的持久访问权限，请重新授权后继续扫描。",
                    fontSize = 11.5.sp,
                    color = c.warn,
                    modifier = Modifier.weight(1f),
                )
                Spacer(Modifier.width(8.dp))
                CloudySecondaryButton(
                    label = "重新授权",
                    onClick = onReauthorize,
                )
            }
        }
    }
}

@Composable
private fun LastScanStatsBlock(stats: ScanResultStats) {
    val c = CloudyTheme.colors
    val timeText = remember(stats.scannedAt) {
        if (stats.scannedAt > 0L) {
            SimpleDateFormat("yyyy-MM-dd HH:mm", Locale.getDefault()).format(Date(stats.scannedAt))
        } else {
            "未知时间"
        }
    }
    Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
        Row(
            modifier = Modifier.fillMaxWidth(),
            horizontalArrangement = Arrangement.SpaceBetween,
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Text(
                text = "上次扫描统计",
                fontSize = 13.sp,
                fontWeight = FontWeight.SemiBold,
                color = c.inkPrimary,
            )
            Text(
                text = timeText,
                style = MaterialTheme.typography.labelMedium,
                color = c.inkMuted,
            )
        }
        FlowRow(
            horizontalArrangement = Arrangement.spacedBy(8.dp),
            verticalArrangement = Arrangement.spacedBy(6.dp),
        ) {
            StatPill("共发现 ${stats.totalFound}")
            StatPill("新增 ${stats.added}")
            StatPill("更新 ${stats.updated}")
            if (stats.skippedShort > 0) StatPill("跳过过短 ${stats.skippedShort}")
            if (stats.skippedExcluded > 0) StatPill("跳过排除 ${stats.skippedExcluded}")
            if (stats.invalidPermissionCount > 0) {
                StatPill("权限失效 ${stats.invalidPermissionCount}", warn = true)
            }
        }
    }
}

@Composable
private fun StatPill(text: String, warn: Boolean = false) {
    val c = CloudyTheme.colors
    Box(
        modifier = Modifier
            .clip(CircleShape)
            .background(if (warn) c.warn.copy(alpha = 0.16f) else c.hoverVeil)
            .padding(horizontal = 10.dp, vertical = 4.dp),
    ) {
        Text(
            text = text,
            fontSize = 11.5.sp,
            fontWeight = FontWeight.Medium,
            color = if (warn) c.warn else c.inkSecondary,
        )
    }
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
            .background(c.hoverVeil)
            .border(0.75.dp, c.hairline, CircleShape)
            .padding(start = 12.dp, end = 6.dp, top = 6.dp, bottom = 6.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Text(
            text = rule,
            fontSize = 12.5.sp,
            fontWeight = FontWeight.Medium,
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

@Composable
private fun DurationOptionChip(
    label: String,
    selected: Boolean,
    onClick: () -> Unit,
) {
    val c = CloudyTheme.colors
    Box(
        modifier = Modifier
            .clip(CircleShape)
            .background(if (selected) c.accentSoft else c.hoverVeil)
            .border(
                width = 1.dp,
                color = if (selected) c.accent else c.hairline,
                shape = CircleShape,
            )
            .clickable(onClick = onClick)
            .padding(horizontal = 14.dp, vertical = 7.dp),
    ) {
        Text(
            text = label,
            fontSize = 12.5.sp,
            fontWeight = if (selected) FontWeight.SemiBold else FontWeight.Medium,
            color = if (selected) c.accent else c.inkSecondary,
        )
    }
}
