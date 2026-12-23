package com.markio520.cloudymusic.ui.screens

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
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
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.text.BasicTextField
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.rounded.Album
import androidx.compose.material.icons.rounded.Close
import androidx.compose.material.icons.rounded.Lyrics
import androidx.compose.material.icons.rounded.ViewInAr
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
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.SolidColor
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.selected
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import com.markio520.cloudymusic.data.download.formatByteSize
import com.markio520.cloudymusic.model.AccentPreset
import com.markio520.cloudymusic.model.AudioQualityPreference
import com.markio520.cloudymusic.model.PlayerStageStyle
import com.markio520.cloudymusic.model.SurfaceMaterial
import com.markio520.cloudymusic.model.ThemePreference
import com.markio520.cloudymusic.overlay.FloatingLyricsConfig
import com.markio520.cloudymusic.ui.MainUiState
import com.markio520.cloudymusic.ui.components.CloudyBrandIcon
import com.markio520.cloudymusic.ui.components.CloudyDialog
import com.markio520.cloudymusic.ui.components.CloudyDropdownMenu
import com.markio520.cloudymusic.ui.components.CloudyIcons
import com.markio520.cloudymusic.ui.components.CloudyMenuItem
import com.markio520.cloudymusic.ui.components.CloudySwitch
import com.markio520.cloudymusic.ui.components.DesktopSegmentedControl
import com.markio520.cloudymusic.ui.components.GroupCard
import com.markio520.cloudymusic.ui.components.GroupHeader
import com.markio520.cloudymusic.ui.components.GroupRow
import com.markio520.cloudymusic.ui.components.PageTitle
import com.markio520.cloudymusic.ui.components.PageTopBar
import com.markio520.cloudymusic.ui.components.TopMistWash
import com.markio520.cloudymusic.ui.theme.CloudyTheme
import com.markio520.cloudymusic.ui.theme.CloudyType

/**
 * 设置 (mock 25/26): large title under a plain back chevron, search field, then grouped cards
 * 账号 / 外观 / 播放 / 存储 as drawn, followed by the remaining groups of the previous settings page.
 */
@Composable
fun SettingsScreen(
    ui: MainUiState,
    onBack: () -> Unit,
    onSelectTheme: (ThemePreference) -> Unit,
    onSelectAccent: (AccentPreset) -> Unit,
    onSelectMaterial: (SurfaceMaterial) -> Unit,
    onSelectStageStyle: (PlayerStageStyle) -> Unit,
    onSelectAudioQuality: (AudioQualityPreference) -> Unit,
    onToggleSwipeToSkip: (Boolean) -> Unit,
    onOpenPrivateCloud: () -> Unit,
    onOpenSources: () -> Unit,
    fadeOnPlayPause: Boolean = true,
    onToggleFadeOnPlayPause: (Boolean) -> Unit = {},
    resumeOnBluetoothReconnect: Boolean = false,
    onToggleResumeOnBluetoothReconnect: (Boolean) -> Unit = {},
    onOpenDownloads: () -> Unit = {},
    onOpenScanManage: () -> Unit = {},
    onScanBrokenAndDuplicates: () -> Unit = {},
    onOpenProAudio: () -> Unit = {},
    floatingLyricsConfig: FloatingLyricsConfig = FloatingLyricsConfig(),
    hasOverlayPermission: Boolean = false,
    onUpdateFloatingLyrics: (FloatingLyricsConfig) -> Unit = {},
    onRequestOverlayPermission: () -> Unit = {},
    onOpenSmartDuplicates: () -> Unit = {},
    onOpenCloudBackup: () -> Unit = {},
    onOpenRecommendPrefs: () -> Unit = {},
    onOpenListeningStats: () -> Unit = {},
    onOpenScenePicker: () -> Unit = {},
    cacheBytes: Long? = null,
    onClearCache: () -> Unit = {},
) {
    val c = CloudyTheme.colors
    var searchQuery by remember { mutableStateOf("") }
    var showQualityMenu by remember { mutableStateOf(false) }
    var showStageMenu by remember { mutableStateOf(false) }
    var confirmClearCache by remember { mutableStateOf(false) }

    val cloudConnected = ui.cloudDevice != null
    val profile = ui.accountProfile
    val enabledSources = remember(ui.sourcePacks) { ui.sourcePacks.count { it.enabled } }

    val query = searchQuery.trim().lowercase()
    fun matches(vararg keywords: String): Boolean {
        if (query.isEmpty()) return true
        return keywords.any { it.lowercase().contains(query) }
    }

    val showAccount = matches("账号", "私人云", "配对", "设备", "授权", "登录")
    val showAppearance = matches("外观", "浅色", "深色", "系统", "主题色", "材质", "纯色", "磨砂", "玻璃", "场景", "换场景", "背景")
    val showPlayback = matches(
        "播放", "舞台", "滑动切歌", "淡入淡出", "音效", "高级音频", "ReplayGain", "交叉渐变", "无缝", "均衡器",
        "音质", "在线音质", "无损", "Hi-Res", "SQ", "高品质",
    )
    val showStorage = matches("存储", "缓存", "清除", "下载", "Wi-Fi", "目录")
    val showLyrics = matches("歌词", "桌面悬浮歌词", "悬浮窗", "翻译", "双行", "字号", "透明度", "锁定")
    val showLocal = matches("本地音乐", "扫描", "目录", "失效", "重复", "查重", "整理", "曲库")
    val showCloudSync = matches("私人云与同步", "同步", "备份", "恢复", "换机")
    val showSources = matches("音源管理", "音源", "扩展", "导入")
    val showRecommend = matches("推荐与听歌记录", "推荐偏好", "听歌统计", "不喜欢", "记录")
    val showSystem = matches("系统与快捷操作", "蓝牙", "重连", "小组件", "快捷方式", "Android Auto", "车载")
    val showAbout = matches("隐私、安全与关于", "隐私", "安全", "离线", "关于", "版本", "AGPL", "Cloudy")

    val anyMatched = showAccount || showAppearance || showPlayback || showStorage ||
        showLyrics || showLocal || showCloudSync || showSources || showRecommend || showSystem || showAbout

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
                    PageTitle("设置")
                    SettingsSearchField(
                        value = searchQuery,
                        onValueChange = { searchQuery = it },
                        modifier = Modifier.padding(start = 20.dp, end = 20.dp, top = 12.dp),
                    )
                }
            }

            if (!anyMatched) {
                item {
                    Text(
                        text = "未找到与「${searchQuery.trim()}」相关的设置项",
                        modifier = Modifier.padding(horizontal = 36.dp, vertical = 28.dp),
                        style = MaterialTheme.typography.bodyMedium,
                        color = c.inkSecondary,
                    )
                }
            }

            // 账号
            if (showAccount) {
                item(key = "account") {
                    GroupHeader("账号")
                    GroupCard {
                        val value = if (cloudConnected) {
                            when {
                                profile != null && profile.deviceLimit > 0 -> "已连接 · ${profile.deviceCount}/${profile.deviceLimit} 台设备"
                                else -> "已连接 · ${profile?.deviceCount ?: 1} 台设备"
                            }
                        } else {
                            "未连接"
                        }
                        GroupRow(title = "私人云", value = value, onClick = onOpenPrivateCloud)
                    }
                }
            }

            // 外观
            if (showAppearance) {
                item(key = "appearance") {
                    GroupHeader("外观")
                    GroupCard {
                        GroupRow(
                            title = "外观",
                            trailing = {
                                DesktopSegmentedControl(
                                    items = listOf(
                                        ThemePreference.LIGHT to "浅色",
                                        ThemePreference.DARK to "深色",
                                        ThemePreference.SYSTEM to "跟随系统",
                                    ),
                                    selected = ui.themePreference,
                                    onSelect = onSelectTheme,
                                )
                            },
                        )
                        AccentSwatchRow(selected = ui.accentPreset, onSelect = onSelectAccent)
                        GroupRow(
                            title = "材质",
                            divider = true,
                            trailing = {
                                DesktopSegmentedControl(
                                    items = listOf(
                                        SurfaceMaterial.SOLID to "纯色",
                                        SurfaceMaterial.FROSTED to "磨砂",
                                        SurfaceMaterial.LIQUID to "玻璃",
                                    ),
                                    selected = ui.surfaceMaterial,
                                    onSelect = onSelectMaterial,
                                )
                            },
                        )
                        GroupRow(
                            title = "首页与播放页场景",
                            value = com.markio520.cloudymusic.ui.player.sceneLabel(ui.scene) +
                                if (ui.scene.dynamic) " · 动态" else "",
                            onClick = onOpenScenePicker,
                            divider = true,
                        )
                    }
                }
            }

            // 播放
            if (showPlayback) {
                item(key = "playback") {
                    GroupHeader("播放")
                    GroupCard {
                        Box {
                            GroupRow(
                                title = "播放页默认舞台",
                                value = ui.stageStyle.label,
                                chevron = false,
                                onClick = { showStageMenu = true },
                                trailing = {
                                    Icon(CloudyIcons.ChevronDown, contentDescription = null, tint = c.inkMuted, modifier = Modifier.size(16.dp))
                                },
                            )
                            CloudyDropdownMenu(expanded = showStageMenu, onDismissRequest = { showStageMenu = false }) {
                                PlayerStageStyle.entries.forEach { st ->
                                    CloudyMenuItem(
                                        label = st.label,
                                        icon = when (st) {
                                            PlayerStageStyle.SCENE -> Icons.Rounded.ViewInAr
                                            PlayerStageStyle.VINYL -> Icons.Rounded.Album
                                            PlayerStageStyle.LYRICS -> Icons.Rounded.Lyrics
                                        },
                                        selected = ui.stageStyle == st,
                                        onClick = {
                                            showStageMenu = false
                                            onSelectStageStyle(st)
                                        },
                                    )
                                }
                            }
                        }
                        SwitchRow("左右滑动切歌", null, ui.swipeToSkip, onCheckedChange = onToggleSwipeToSkip)
                        SwitchRow("播放暂停淡入淡出", "减少开始与暂停时的音量突变", fadeOnPlayPause, onCheckedChange = onToggleFadeOnPlayPause)
                        GroupRow(
                            title = "在线音质",
                            subtitle = "实际音质取决于音源",
                            divider = true,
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
                        GroupRow(title = "音效", value = "调节…", onClick = onOpenProAudio, divider = true)
                    }
                }
            }

            // 存储
            if (showStorage) {
                item(key = "storage") {
                    GroupHeader("存储")
                    GroupCard {
                        GroupRow(
                            title = "缓存",
                            value = if (cacheBytes != null) "已用 ${formatByteSize(cacheBytes)} · 清除" else "清除",
                            chevron = false,
                            onClick = { confirmClearCache = true },
                        )
                        GroupRow(
                            title = "下载与缓存管理",
                            value = "目录 · Wi-Fi",
                            onClick = onOpenDownloads,
                            divider = true,
                        )
                    }
                }
            }

            // 歌词
            if (showLyrics) {
                item(key = "lyrics") {
                    GroupHeader("歌词")
                    GroupCard {
                        SwitchRow(
                            title = "桌面悬浮歌词",
                            subtitle = if (hasOverlayPermission) "在其他应用上方显示实时歌词" else "开启时才会申请悬浮窗权限",
                            checked = floatingLyricsConfig.enabled,
                            first = true,
                            onCheckedChange = { wantEnable ->
                                if (wantEnable && !hasOverlayPermission) {
                                    onRequestOverlayPermission()
                                } else {
                                    onUpdateFloatingLyrics(floatingLyricsConfig.copy(enabled = wantEnable))
                                }
                            },
                        )
                        if (floatingLyricsConfig.enabled || hasOverlayPermission) {
                            SwitchRow("双行歌词", "同时显示当前句与下一句或翻译", floatingLyricsConfig.twoLines) {
                                onUpdateFloatingLyrics(floatingLyricsConfig.copy(twoLines = it))
                            }
                            SwitchRow("优先显示翻译", null, floatingLyricsConfig.showTranslation) {
                                onUpdateFloatingLyrics(floatingLyricsConfig.copy(showTranslation = it))
                            }
                            SwitchRow("暂停时自动隐藏", null, floatingLyricsConfig.hideWhenPaused) {
                                onUpdateFloatingLyrics(floatingLyricsConfig.copy(hideWhenPaused = it))
                            }
                            SwitchRow("锁定位置（防误触）", null, floatingLyricsConfig.locked) {
                                onUpdateFloatingLyrics(floatingLyricsConfig.copy(locked = it))
                            }
                            GroupRow(
                                title = "字号",
                                divider = true,
                                trailing = {
                                    val sizes = listOf(14f to "小", 16f to "标准", 19f to "大", 22f to "特大")
                                    val current = sizes.minBy { kotlin.math.abs(it.first - floatingLyricsConfig.fontSizeSp) }.first
                                    DesktopSegmentedControl(
                                        items = sizes.map { it.first to it.second },
                                        selected = current,
                                        onSelect = { onUpdateFloatingLyrics(floatingLyricsConfig.copy(fontSizeSp = it)) },
                                    )
                                },
                            )
                            GroupRow(
                                title = "不透明度",
                                divider = true,
                                trailing = {
                                    val alphas = listOf(0.55f to "55%", 0.75f to "75%", 0.88f to "88%", 1.0f to "100%")
                                    val current = alphas.minBy { kotlin.math.abs(it.first - floatingLyricsConfig.alpha) }.first
                                    DesktopSegmentedControl(
                                        items = alphas,
                                        selected = current,
                                        onSelect = { onUpdateFloatingLyrics(floatingLyricsConfig.copy(alpha = it)) },
                                    )
                                },
                            )
                            GroupRow(
                                title = "颜色",
                                divider = true,
                                trailing = {
                                    val colors = listOf("#FFFFFF" to "白色", "#89EBCB" to "薄荷", "#FFDB88" to "暖黄", "#FFABCC" to "粉色")
                                    val current = colors.firstOrNull { it.first == floatingLyricsConfig.textColorHex }?.first ?: ""
                                    Box(Modifier.horizontalScroll(rememberScrollState())) {
                                        DesktopSegmentedControl(
                                            items = colors,
                                            selected = current,
                                            onSelect = { onUpdateFloatingLyrics(floatingLyricsConfig.copy(textColorHex = it)) },
                                        )
                                    }
                                },
                            )
                        }
                    }
                }
            }

            // 本地音乐
            if (showLocal) {
                item(key = "local") {
                    GroupHeader("本地音乐")
                    GroupCard {
                        GroupRow(title = "本地与扫描", value = "${ui.scanConfig.folders.size} 个文件夹", onClick = onOpenScanManage)
                        GroupRow(title = "查重整理", onClick = onOpenSmartDuplicates, divider = true)
                        GroupRow(title = "失效与重复歌曲体检", value = "检查", onClick = onScanBrokenAndDuplicates, divider = true)
                    }
                }
            }

            // 私人云与同步
            if (showCloudSync) {
                item(key = "cloud") {
                    GroupHeader("私人云与同步")
                    GroupCard {
                        GroupRow(
                            title = "同步范围与策略",
                            value = if (cloudConnected) null else "需先连接",
                            onClick = onOpenPrivateCloud,
                        )
                        GroupRow(title = "备份与恢复", onClick = onOpenCloudBackup, divider = true)
                    }
                }
            }

            // 音源
            if (showSources) {
                item(key = "sources") {
                    GroupHeader("音源")
                    GroupCard {
                        GroupRow(
                            title = "音源管理",
                            value = if (enabledSources > 0) "$enabledSources 个已启用" else "未启用",
                            onClick = onOpenSources,
                        )
                    }
                }
            }

            // 推荐与听歌记录
            if (showRecommend) {
                item(key = "recommend") {
                    GroupHeader("推荐与听歌记录")
                    GroupCard {
                        GroupRow(title = "推荐偏好", onClick = onOpenRecommendPrefs)
                        GroupRow(title = "听歌统计", onClick = onOpenListeningStats, divider = true)
                    }
                }
            }

            // 系统与快捷操作
            if (showSystem) {
                item(key = "system") {
                    GroupHeader("系统")
                    GroupCard {
                        SwitchRow(
                            title = "蓝牙重连后自动续播",
                            subtitle = "默认关闭，避免意外外放",
                            checked = resumeOnBluetoothReconnect,
                            first = true,
                            onCheckedChange = onToggleResumeOnBluetoothReconnect,
                        )
                        GroupRow(
                            title = "桌面小组件与快捷方式",
                            subtitle = "在系统桌面添加播放小组件，长按应用图标固定歌单",
                            divider = true,
                        )
                        GroupRow(
                            title = "Android Auto 车载",
                            subtitle = "连接车机后自动可用",
                            value = "已就绪",
                            valueColor = c.emerald,
                            divider = true,
                        )
                    }
                }
            }

            // 隐私、安全与关于
            if (showAbout) {
                item(key = "about") {
                    GroupHeader("关于")
                    GroupCard {
                        Column(Modifier.fillMaxWidth().padding(16.dp)) {
                            Row(verticalAlignment = Alignment.CenterVertically) {
                                CloudyBrandIcon(size = 42.dp, cornerRadius = 12.dp)
                                Spacer(Modifier.width(12.dp))
                                Column {
                                    Text("Cloudy", fontSize = CloudyType.Body, fontWeight = FontWeight.Bold, color = c.inkPrimary)
                                    Text("v1.0.0 · Android · GNU AGPL v3", style = MaterialTheme.typography.bodyMedium, color = c.inkSecondary)
                                }
                            }
                            Spacer(Modifier.height(10.dp))
                            Text(
                                text = "听歌记录、推荐与本地曲库完全在本机离线运行；私人云凭据加密保存在本机，备份与同步不上传凭据或本地路径。",
                                style = MaterialTheme.typography.bodyMedium,
                                color = c.inkSecondary,
                            )
                            Spacer(Modifier.height(6.dp))
                            Text(
                                text = "保留原作 Cloudy / Cloudy Independent 与各贡献者署名。完全离线独立可用，私人云始终可选。",
                                style = MaterialTheme.typography.bodyMedium,
                                color = c.inkMuted,
                            )
                        }
                    }
                }
            }
        }
    }

    if (confirmClearCache) {
        CloudyDialog(
            title = "清除缓存？",
            subtitle = "将清理封面与播放临时缓存${cacheBytes?.let { "（约 ${formatByteSize(it)}）" } ?: ""}。" +
                "已下载的音乐、本地曲库和进行中的下载不受影响，封面会在浏览时重新加载。",
            onDismissRequest = { confirmClearCache = false },
            confirmLabel = "清除",
            isDanger = true,
            onConfirm = {
                confirmClearCache = false
                onClearCache()
            },
        ) {}
    }
}

/** 40dp pill search field (mock `.field`). */
@Composable
private fun SettingsSearchField(value: String, onValueChange: (String) -> Unit, modifier: Modifier = Modifier) {
    val c = CloudyTheme.colors
    Row(
        modifier = modifier
            .fillMaxWidth()
            .height(40.dp)
            .clip(CircleShape)
            .background(c.hoverVeil.copy(alpha = if (c.isDark) 0.08f else 0.055f))
            .padding(start = 14.dp, end = 6.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Icon(CloudyIcons.Search, contentDescription = null, tint = c.inkMuted, modifier = Modifier.size(18.dp))
        Spacer(Modifier.width(8.dp))
        Box(modifier = Modifier.weight(1f), contentAlignment = Alignment.CenterStart) {
            if (value.isEmpty()) {
                Text("搜索设置", fontSize = CloudyType.Body, color = c.inkMuted)
            }
            BasicTextField(
                value = value,
                onValueChange = onValueChange,
                singleLine = true,
                textStyle = MaterialTheme.typography.bodyLarge.copy(color = c.inkPrimary),
                cursorBrush = SolidColor(c.accent),
                modifier = Modifier.fillMaxWidth(),
            )
        }
        if (value.isNotEmpty()) {
            IconButton(onClick = { onValueChange("") }, modifier = Modifier.size(28.dp)) {
                Icon(Icons.Rounded.Close, contentDescription = "清空搜索", tint = c.inkMuted, modifier = Modifier.size(15.dp))
            }
        }
    }
}

/** 主题色 row: label + current name, then 9 swatches (28dp) in one row; selected gets a double ring. */
@Composable
private fun AccentSwatchRow(selected: AccentPreset, onSelect: (AccentPreset) -> Unit) {
    val c = CloudyTheme.colors
    Column(Modifier.fillMaxWidth()) {
        GroupRow(title = "主题色", value = selected.label, divider = true)
        Row(
            modifier = Modifier
                .fillMaxWidth()
                .padding(start = 12.dp, end = 12.dp, bottom = 10.dp),
            horizontalArrangement = Arrangement.SpaceBetween,
        ) {
            AccentPreset.entries.forEach { preset ->
                val active = preset == selected
                val swatch = Color(preset.swatchHex)
                Box(
                    modifier = Modifier
                        .size(36.dp)
                        .clip(CircleShape)
                        .semantics {
                            contentDescription = preset.label
                            this.selected = active
                        }
                        .clickable(role = Role.RadioButton) { onSelect(preset) }
                        .then(if (active) Modifier.border(2.dp, if (preset == AccentPreset.COVER) c.accent else swatch, CircleShape) else Modifier),
                    contentAlignment = Alignment.Center,
                ) {
                    Box(
                        Modifier
                            .size(28.dp)
                            .clip(CircleShape)
                            .background(
                                if (preset == AccentPreset.COVER) {
                                    Brush.sweepGradient(
                                        listOf(Color(0xFFF2B48A), Color(0xFF2E6F86), Color(0xFF24365C), Color(0xFFE2559B), Color(0xFFF2B48A)),
                                    )
                                } else {
                                    SolidColor(swatch)
                                },
                            ),
                    )
                }
            }
        }
    }
}

@Composable
private fun SwitchRow(
    title: String,
    subtitle: String?,
    checked: Boolean,
    first: Boolean = false,
    onCheckedChange: (Boolean) -> Unit,
) {
    GroupRow(
        title = title,
        subtitle = subtitle,
        divider = !first,
        onClick = { onCheckedChange(!checked) },
        chevron = false,
        trailing = { CloudySwitch(checked = checked, onCheckedChange = onCheckedChange) },
    )
}
