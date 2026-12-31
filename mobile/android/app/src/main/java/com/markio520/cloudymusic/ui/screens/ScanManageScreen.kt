@file:OptIn(androidx.compose.foundation.layout.ExperimentalLayoutApi::class)

package com.markio520.cloudymusic.ui.screens

import androidx.compose.ui.unit.sp
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.selection.toggleable
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material3.Checkbox
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.semantics.Role
import com.markio520.cloudymusic.data.local.LibraryManager
import com.markio520.cloudymusic.data.local.ScanConfig
import com.markio520.cloudymusic.data.local.ScanProgress
import com.markio520.cloudymusic.data.local.ScanFolderEntry
import com.markio520.cloudymusic.data.local.ScanResultStats
import com.markio520.cloudymusic.ui.components.CloudyDialog
import com.markio520.cloudymusic.ui.components.CloudyMenuSheet
import com.markio520.cloudymusic.ui.components.CloudyIcons
import com.markio520.cloudymusic.ui.components.CloudyMenuItem
import com.markio520.cloudymusic.ui.components.CloudyPrimaryButton
import com.markio520.cloudymusic.ui.components.CloudyTextField
import com.markio520.cloudymusic.ui.components.DesktopSegmentedControl
import com.markio520.cloudymusic.ui.components.GroupCard
import com.markio520.cloudymusic.ui.components.GroupHeader
import com.markio520.cloudymusic.ui.components.GroupNote
import com.markio520.cloudymusic.ui.components.GroupRow
import com.markio520.cloudymusic.ui.components.LabeledField
import com.markio520.cloudymusic.ui.components.IconTile
import com.markio520.cloudymusic.ui.components.PageTitle
import com.markio520.cloudymusic.ui.components.PageTopBar
import com.markio520.cloudymusic.ui.components.PlainIconButton
import com.markio520.cloudymusic.ui.components.TopMistWash
import com.markio520.cloudymusic.ui.components.sideInsets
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
    onAddExcludedFolders: (List<String>) -> Unit,
    onRemoveExcludedFolder: (String) -> Unit,
    onChangeMinDurationSec: (Int) -> Unit,
    onRescanAll: () -> Unit,
    onIncrementalScan: () -> Unit,
    onStopScan: () -> Unit,
    progress: ScanProgress? = null,
    /** Folders with songs and how many: the choices for 排除的文件夹. */
    folderChoices: List<Pair<String, Int>> = emptyList(),
    trackCount: Int = 0,
    losslessCount: Int? = 0,
    onOpenDuplicates: (() -> Unit)? = null,
    onChangeMinFileSizeKb: (Int) -> Unit = {},
    onPickExcludedFolder: () -> Unit = {},
) {
    val c = CloudyTheme.colors
    var pendingRemoveFolder by remember { mutableStateOf<ScanFolderEntry?>(null) }
    var showAddExcludedDialog by rememberSaveable { mutableStateOf(false) }
    var excludedInput by rememberSaveable { mutableStateOf("") }
    var excludedPicks by rememberSaveable { mutableStateOf(emptySet<String>()) }
    var showCustomDurationDialog by rememberSaveable { mutableStateOf(false) }
    var customDurationInput by rememberSaveable { mutableStateOf(config.minDurationSec.toString()) }
    var showExcluded by rememberSaveable { mutableStateOf(false) }
    var sizeInput by rememberSaveable { mutableStateOf<String?>(null) }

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
                    PageTitle("扫描管理")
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
                                    text = if (losslessCount == null) "%,d 首 · 正在统计".format(trackCount)
                                        else "%,d 首 · %,d 首无损".format(trackCount, losslessCount),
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
                        FlowRow(
                            modifier = Modifier.padding(top = 14.dp),
                            horizontalArrangement = Arrangement.spacedBy(14.dp),
                        ) {
                            CloudyPrimaryButton(
                                label = scanButtonLabel(isScanning, progress),
                                icon = CloudyIcons.Refresh,
                                enabled = !isScanning,
                                onClick = onIncrementalScan,
                                compact = true,
                                modifier = Modifier.heightIn(min = 48.dp),
                            )
                            Text(
                                text = if (isScanning) "停止" else "完整重新扫描",
                                modifier = Modifier
                                    .clip(CircleShape)
                                    .clickable(role = Role.Button, onClick = if (isScanning) onStopScan else onRescanAll)
                                    .padding(horizontal = 10.dp, vertical = 16.dp),
                                fontSize = CloudyType.Control,
                                fontWeight = FontWeight.SemiBold,
                                color = c.accentInk,
                            )
                        }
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
                        titleColor = c.accentInk,
                        titleWeight = FontWeight.SemiBold,
                        leading = { Icon(CloudyIcons.Add, null, tint = c.accent, modifier = Modifier.size(22.dp)) },
                        chevron = false,
                        onClick = onAddScanFolder,
                        divider = config.folders.isNotEmpty(),
                    )
                }
                GroupNote("移除文件夹只更新曲库，手机里的文件还在。")
            }

            // Filters
            item(key = "filters") {
                GroupHeader("过滤")
                GroupCard {
                    val current = config.minDurationSec
                    val customLabel = if (current !in DURATION_SEGMENTS) "$current 秒" else "自定义"
                    GroupRow(
                        title = "忽略短于",
                    )
                    Box(Modifier.fillMaxWidth().padding(start = 16.dp, end = 16.dp, bottom = 10.dp)) {
                            DesktopSegmentedControl(
                                fill = true,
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
                    }
                    GroupRow(
                        title = "忽略小于",
                        value = if (config.minFileSizeKb > 0) "${config.minFileSizeKb} KB" else "不限",
                        onClick = { sizeInput = config.minFileSizeKb.toString() },
                        divider = true,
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
                        GroupRow(
                            title = "从系统选择排除目录…",
                            leading = { Icon(CloudyIcons.Folder, null, tint = c.accent, modifier = Modifier.size(22.dp)) },
                            onClick = onPickExcludedFolder,
                        )
                        Column(Modifier.fillMaxWidth().padding(start = 16.dp, end = 16.dp, bottom = 12.dp)) {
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
                                            excludedPicks = emptySet()
                                            showAddExcludedDialog = true
                                        }
                                        .padding(horizontal = 8.dp, vertical = 6.dp),
                                    fontSize = CloudyType.Control,
                                    fontWeight = FontWeight.SemiBold,
                                    color = c.accentInk,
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
            subtitle = "其中的歌会移出曲库，手机里的文件还在。",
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
            onDismissRequest = { showAddExcludedDialog = false },
            confirmLabel = "添加",
            confirmEnabled = excludedInput.isNotBlank() || excludedPicks.isNotEmpty(),
            onConfirm = {
                // Typed text narrows the list; it is a rule of its own only when nothing was picked.
                onAddExcludedFolders(excludedPicks.toList().ifEmpty { listOf(excludedInput.trim()) })
                showAddExcludedDialog = false
            },
        ) {
            CloudyTextField(
                value = excludedInput,
                onValueChange = { excludedInput = it },
                placeholder = "文件夹名称或路径",
            )
            val query = excludedInput.trim()
            val choices = rememberRows(folderChoices.size, SnapshotRef(folderChoices), query, config.excludedFolders) {
                folderChoices.filter { (path, _) ->
                    path.contains(query, ignoreCase = true) && !LibraryManager.isFolderExcluded(path, config.excludedFolders)
                }
            }
            if (choices == null || losslessCount == null) Text("正在查找文件夹…", fontSize = CloudyType.Secondary, lineHeight = 19.sp, color = c.inkSecondary)
            LazyColumn(Modifier.weight(1f, fill = false)) {
                items(choices.orEmpty(), key = { it.first }, contentType = { "folder" }) { (path, count) ->
                    val picked = path in excludedPicks
                    Row(
                        Modifier.fillMaxWidth()
                            .toggleable(picked, role = Role.Checkbox) { excludedPicks = if (it) excludedPicks + path else excludedPicks - path }
                            .padding(vertical = 4.dp),
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        Checkbox(checked = picked, onCheckedChange = null, modifier = Modifier.padding(10.dp))
                        Text(path, Modifier.weight(1f), fontSize = CloudyType.Body, color = c.inkPrimary, maxLines = 2, overflow = TextOverflow.Ellipsis)
                        Text("$count 首", fontSize = CloudyType.Secondary, color = c.inkMuted)
                    }
                }
            }
        }
    }

    sizeInput?.let { input ->
        val kb = input.toIntOrNull()?.takeIf { it >= 0 }
        CloudyDialog(
            title = "最小文件大小",
            onDismissRequest = { sizeInput = null },
            confirmLabel = "保存",
            confirmEnabled = kb != null,
            onConfirm = {
                kb?.let(onChangeMinFileSizeKb)
                sizeInput = null
            },
        ) {
            LabeledField(
                "最小文件大小（KB）", input, { sizeInput = it.filter(Char::isDigit) }, "KB",
                keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Number),
            )
            Text("以 KB 为单位，填 0 表示不限。无法获取大小的文件会保留。", fontSize = CloudyType.Secondary, lineHeight = 19.sp, color = c.inkSecondary)
        }
    }

    // Custom min duration dialog
    if (showCustomDurationDialog) {
        val parsedSec = customDurationInput.trim().toIntOrNull()
        CloudyDialog(
            title = "自定义最短时长",
            onDismissRequest = { showCustomDurationDialog = false },
            confirmLabel = "保存",
            confirmEnabled = parsedSec != null && parsedSec >= 0,
            onConfirm = {
                parsedSec?.let { onChangeMinDurationSec(it) }
                showCustomDurationDialog = false
            },
        ) {
            LabeledField(
                "最短时长（秒）", customDurationInput, { input -> customDurationInput = input.filter { it.isDigit() } }, "秒",
                keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Number),
            )
        }
    }
}

internal fun scanButtonLabel(isScanning: Boolean, progress: ScanProgress?): String = when {
    !isScanning -> "扫描新歌曲"
    progress == null || progress.total == 0 -> "扫描中…"
    else -> "扫描中 ${progress.done}/${progress.total}"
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
        if (!entry.permissionValid) add(if (entry.enabled) "权限失效，点按重新授权" else "权限失效，需重新授权")
    }.joinToString(" · ")
    GroupRow(
        title = entry.displayName,
        subtitle = status,
        subtitleColor = if (!entry.permissionValid) c.warn else c.inkSecondary,
        titleColor = if (entry.enabled) c.inkPrimary else c.inkSecondary,
        leading = { Icon(CloudyIcons.Folder, null, tint = c.inkSecondary, modifier = Modifier.size(22.dp)) },
        chevron = false,
        divider = divider,
        onClick = if (!entry.permissionValid && entry.enabled) onReauthorize else ({ menu = true }),
        trailing = {
            Box {
                PlainIconButton(
                    icon = CloudyIcons.MoreV,
                    contentDescription = "文件夹操作",
                    onClick = { menu = true },
                    tint = c.inkMuted,
                    iconSize = 18.dp,
                    modifier = Modifier.size(48.dp),
                )
                CloudyMenuSheet(expanded = menu, onDismissRequest = { menu = false }, title = "扫描选项") {
                    CloudyMenuItem(
                        label = if (entry.enabled) "停用扫描" else "启用扫描",
                        icon = if (entry.enabled) CloudyIcons.ToggleOff else CloudyIcons.ToggleOn,
                        onClick = { menu = false; onToggleEnabled(!entry.enabled) },
                    )
                    if (!entry.permissionValid) {
                        CloudyMenuItem(label = "重新授权…", icon = CloudyIcons.Key, onClick = { menu = false; onReauthorize() })
                    }
                    CloudyMenuItem(
                        label = "移除…",
                        icon = CloudyIcons.Trash,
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
                imageVector = CloudyIcons.Close,
                contentDescription = "移除排除目录 $rule",
                tint = c.inkMuted,
                modifier = Modifier.size(13.dp),
            )
        }
    }
}
