@file:OptIn(androidx.compose.foundation.layout.ExperimentalLayoutApi::class)

package com.markio520.cloudymusic.ui.screens

import androidx.compose.foundation.background
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.rememberScrollState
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
import androidx.compose.foundation.text.BasicTextField
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.rounded.ArrowBack
import androidx.compose.material.icons.rounded.Album
import androidx.compose.material.icons.rounded.ChevronRight
import androidx.compose.material.icons.rounded.Close
import androidx.compose.material.icons.rounded.HighQuality
import androidx.compose.material.icons.rounded.KeyboardArrowDown
import androidx.compose.material.icons.rounded.Lyrics
import androidx.compose.material.icons.rounded.Search
import androidx.compose.material.icons.rounded.ViewInAr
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
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.SolidColor
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.selected
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.markio520.cloudymusic.model.AccentPreset
import com.markio520.cloudymusic.model.AudioQualityPreference
import com.markio520.cloudymusic.model.PlayerStageStyle
import com.markio520.cloudymusic.model.SurfaceMaterial
import com.markio520.cloudymusic.model.ThemePreference
import com.markio520.cloudymusic.overlay.FloatingLyricsConfig
import com.markio520.cloudymusic.ui.MainUiState
import com.markio520.cloudymusic.ui.components.CircularIconButton
import com.markio520.cloudymusic.ui.components.CloudyBrandIcon
import com.markio520.cloudymusic.ui.components.CloudyDropdownMenu
import com.markio520.cloudymusic.ui.components.CloudyMenuItem
import com.markio520.cloudymusic.ui.components.CloudySwitch
import com.markio520.cloudymusic.ui.components.DesktopSegmentedControl
import com.markio520.cloudymusic.ui.components.GlassCard
import com.markio520.cloudymusic.ui.components.TopMistWash
import com.markio520.cloudymusic.ui.theme.CloudyCorners
import com.markio520.cloudymusic.ui.theme.CloudyTheme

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
) {
    val c = CloudyTheme.colors
    var searchQuery by remember { mutableStateOf("") }
    var showQualityMenu by remember { mutableStateOf(false) }
    var showStageMenu by remember { mutableStateOf(false) }

    val cloudConnected = ui.cloudDevice != null
    val profile = ui.accountProfile
    val enabledSources = remember(ui.sourcePacks) { ui.sourcePacks.count { it.enabled } }

    val query = searchQuery.trim().lowercase()
    fun matches(vararg keywords: String): Boolean {
        if (query.isEmpty()) return true
        return keywords.any { it.lowercase().contains(query) }
    }

    val showAccount = matches("账号与设备", "私人云", "配对", "设备", "授权", "登录")
    val showAppearance = matches("外观与主题", "浅色", "深色", "系统", "主题色", "材质", "纯色", "磨砂", "玻璃", "场景", "换场景", "背景")
    val showPlayback = matches("播放与音效", "舞台", "滑动切歌", "淡入淡出", "高级音频", "ReplayGain", "交叉渐变", "无缝", "均衡器", "音效")
    val showQuality = matches("音质选择", "在线音质", "无损", "Hi-Res", "SQ", "高品质")
    val showLyrics = matches("歌词与显示", "桌面悬浮歌词", "悬浮窗", "翻译", "双行", "字号", "透明度", "锁定")
    val showDownload = matches("下载与存储", "下载", "缓存", "Wi-Fi", "目录")
    val showLocal = matches("本地音乐管理", "扫描", "目录", "失效", "重复", "查重", "整理", "曲库")
    val showCloudSync = matches("私人云与同步", "同步", "备份", "恢复", "换机")
    val showSources = matches("音源管理", "音源", "扩展", "导入")
    val showRecommend = matches("推荐与听歌记录", "推荐偏好", "听歌统计", "不喜欢", "记录")
    val showSystem = matches("系统与快捷操作", "蓝牙", "重连", "小组件", "快捷方式", "Android Auto", "车载")
    val showAbout = matches("隐私、安全与关于", "隐私", "安全", "离线", "关于", "版本", "AGPL", "Cloudy")

    val anyMatched = showAccount || showAppearance || showPlayback || showQuality ||
        showLyrics || showDownload || showLocal || showCloudSync ||
        showSources || showRecommend || showSystem || showAbout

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
            // Header + Search Box
            item {
                Column(verticalArrangement = Arrangement.spacedBy(10.dp)) {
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
                            text = "外观与设置",
                            fontSize = 20.sp,
                            fontWeight = FontWeight.ExtraBold,
                            color = c.inkPrimary,
                        )
                    }

                    Row(
                        modifier = Modifier
                            .fillMaxWidth()
                            .height(40.dp)
                            .clip(CircleShape)
                            .background(c.surface)
                            .border(1.dp, c.hairline, CircleShape)
                            .padding(horizontal = 14.dp),
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        Icon(
                            imageVector = Icons.Rounded.Search,
                            contentDescription = null,
                            tint = c.inkMuted,
                            modifier = Modifier.size(17.dp),
                        )
                        Spacer(Modifier.width(8.dp))
                        Box(modifier = Modifier.weight(1f), contentAlignment = Alignment.CenterStart) {
                            if (searchQuery.isEmpty()) {
                                Text(
                                    text = "搜索设置项（如：悬浮歌词、备份、音效）",
                                    fontSize = 13.sp,
                                    color = c.inkMuted,
                                )
                            }
                            BasicTextField(
                                value = searchQuery,
                                onValueChange = { searchQuery = it },
                                singleLine = true,
                                textStyle = MaterialTheme.typography.bodyLarge.copy(color = c.inkPrimary, fontSize = 13.5.sp),
                                cursorBrush = SolidColor(c.accent),
                                modifier = Modifier.fillMaxWidth(),
                            )
                        }
                        if (searchQuery.isNotEmpty()) {
                            IconButton(onClick = { searchQuery = "" }, modifier = Modifier.size(28.dp)) {
                                Icon(Icons.Rounded.Close, contentDescription = "清空搜索", tint = c.inkMuted, modifier = Modifier.size(15.dp))
                            }
                        }
                    }
                }
            }

            if (!anyMatched) {
                item {
                    GlassCard(cornerRadius = CloudyCorners.Pane, padding = 18.dp) {
                        Text(
                            text = "未找到与「${searchQuery.trim()}」相关的设置项",
                            style = MaterialTheme.typography.bodyMedium,
                            color = c.inkSecondary,
                        )
                    }
                }
            }

            // 1. 账号与设备
            if (showAccount) {
                item {
                    SettingsGroupLabel("账号与设备")
                    GlassCard(cornerRadius = CloudyCorners.Pane, padding = 16.dp) {
                        Row(
                            modifier = Modifier
                                .fillMaxWidth()
                                .clickable(onClick = onOpenPrivateCloud)
                                .padding(vertical = 2.dp),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.SpaceBetween,
                        ) {
                            Column(modifier = Modifier.weight(1f)) {
                                Text(
                                    text = if (cloudConnected) "已连接私人云" else "未连接私人云",
                                    fontSize = 14.sp,
                                    fontWeight = FontWeight.SemiBold,
                                    color = c.inkPrimary,
                                )
                                Spacer(Modifier.height(2.dp))
                                val statusMeta = if (cloudConnected) {
                                    if (profile != null && profile.deviceLimit > 0) {
                                        "${profile.deviceCount}/${profile.deviceLimit} 台已授权设备"
                                    } else {
                                        "${profile?.deviceCount ?: 1} 台已授权设备"
                                    }
                                } else {
                                    "可用配对码或账号登录"
                                }
                                Text(
                                    text = statusMeta,
                                    style = MaterialTheme.typography.labelMedium,
                                    color = if (cloudConnected) c.emerald else c.inkSecondary,
                                )
                            }
                            Icon(Icons.Rounded.ChevronRight, contentDescription = null, tint = c.inkMuted, modifier = Modifier.size(16.dp))
                        }
                    }
                }
            }

            // 2. 外观与主题
            if (showAppearance) {
                item {
                    SettingsGroupLabel("外观与主题")
                    GlassCard(cornerRadius = CloudyCorners.Pane, padding = 16.dp) {
                        Row(
                            modifier = Modifier.fillMaxWidth(),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.SpaceBetween,
                        ) {
                            Text("外观", fontSize = 14.sp, fontWeight = FontWeight.Medium, color = c.inkPrimary)
                            DesktopSegmentedControl(
                                items = listOf(
                                    ThemePreference.LIGHT to "浅色",
                                    ThemePreference.DARK to "深色",
                                    ThemePreference.SYSTEM to "系统",
                                ),
                                selected = ui.themePreference,
                                onSelect = onSelectTheme,
                            )
                        }

                        HorizontalDivider(modifier = Modifier.padding(vertical = 14.dp), color = c.hairline)

                        Column(Modifier.fillMaxWidth()) {
                            Text("主题色 · ${ui.accentPreset.label}", fontSize = 14.sp, color = c.inkPrimary)
                            FlowRow(modifier = Modifier.fillMaxWidth()) {
                                AccentPreset.entries.forEach { preset ->
                                    val active = ui.accentPreset == preset
                                    val ringMod = if (active) {
                                        Modifier
                                            .size(22.dp)
                                            .border(1.8.dp, c.inkPrimary, CircleShape)
                                            .padding(2.5.dp)
                                    } else {
                                        Modifier.size(19.dp)
                                    }
                                    Box(
                                        modifier = Modifier
                                            .size(42.dp)
                                            .semantics {
                                                contentDescription = preset.label
                                                selected = active
                                            }
                                            .clickable { onSelectAccent(preset) },
                                        contentAlignment = Alignment.Center,
                                    ) {
                                        Box(
                                            modifier = ringMod
                                                .clip(CircleShape)
                                                .then(
                                                    if (preset == AccentPreset.COVER) {
                                                        Modifier.background(
                                                            Brush.sweepGradient(
                                                                listOf(
                                                                    Color(0xFFE14249),
                                                                    Color(0xFFE0A526),
                                                                    Color(0xFF4E9E60),
                                                                    Color(0xFF2E9191),
                                                                    Color(0xFF3D7BD9),
                                                                    Color(0xFF7C5CD6),
                                                                    Color(0xFFD6608E),
                                                                    Color(0xFFE14249),
                                                                ),
                                                            ),
                                                        )
                                                    } else {
                                                        Modifier.background(Color(preset.swatchHex))
                                                    },
                                                ),
                                        )
                                    }
                                }
                            }
                        }

                        HorizontalDivider(modifier = Modifier.padding(vertical = 14.dp), color = c.hairline)

                        SettingsLinkRow(
                            title = "首页与播放页场景",
                            subtitle = com.markio520.cloudymusic.ui.player.sceneLabel(ui.scene) +
                                if (ui.scene.dynamic) " · 动态效果" else "",
                            onClick = onOpenScenePicker,
                        )

                        HorizontalDivider(modifier = Modifier.padding(vertical = 14.dp), color = c.hairline)

                        Row(
                            modifier = Modifier.fillMaxWidth(),
                            horizontalArrangement = Arrangement.spacedBy(10.dp),
                        ) {
                            MaterialPreviewCard(
                                material = SurfaceMaterial.SOLID,
                                selected = ui.surfaceMaterial == SurfaceMaterial.SOLID,
                                onClick = { onSelectMaterial(SurfaceMaterial.SOLID) },
                                modifier = Modifier.weight(1f),
                            )
                            MaterialPreviewCard(
                                material = SurfaceMaterial.FROSTED,
                                selected = ui.surfaceMaterial == SurfaceMaterial.FROSTED,
                                onClick = { onSelectMaterial(SurfaceMaterial.FROSTED) },
                                modifier = Modifier.weight(1f),
                            )
                            MaterialPreviewCard(
                                material = SurfaceMaterial.LIQUID,
                                selected = ui.surfaceMaterial == SurfaceMaterial.LIQUID,
                                onClick = { onSelectMaterial(SurfaceMaterial.LIQUID) },
                                modifier = Modifier.weight(1f),
                            )
                        }
                    }
                }
            }

            // 3. 播放与音效
            if (showPlayback) {
                item {
                    SettingsGroupLabel("播放与音效")
                    GlassCard(cornerRadius = CloudyCorners.Pane, padding = 16.dp) {
                        SettingsLinkRow(
                            title = "高级音频与音效",
                            subtitle = "ReplayGain 音量平衡、交叉渐变、无缝播放与输出策略",
                            onClick = onOpenProAudio,
                        )

                        HorizontalDivider(modifier = Modifier.padding(vertical = 11.dp), color = c.hairline)

                        Box {
                            Row(
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .clickable { showStageMenu = true }
                                    .padding(vertical = 4.dp),
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.SpaceBetween,
                            ) {
                                Text("播放页默认舞台", fontSize = 14.sp, fontWeight = FontWeight.Medium, color = c.inkPrimary)
                                Row(verticalAlignment = Alignment.CenterVertically) {
                                    Text(ui.stageStyle.label, fontSize = 12.5.sp, color = c.inkSecondary)
                                    Icon(Icons.Rounded.KeyboardArrowDown, contentDescription = null, tint = c.inkMuted, modifier = Modifier.size(16.dp))
                                }
                            }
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

                        HorizontalDivider(modifier = Modifier.padding(vertical = 11.dp), color = c.hairline)

                        SettingsSwitchRow(
                            title = "播放页左右滑动切歌",
                            subtitle = null,
                            checked = ui.swipeToSkip,
                            onCheckedChange = onToggleSwipeToSkip,
                        )

                        HorizontalDivider(modifier = Modifier.padding(vertical = 11.dp), color = c.hairline)

                        SettingsSwitchRow(
                            title = "启停平滑淡入淡出",
                            subtitle = "减少播放开始与暂停时的音量突变",
                            checked = fadeOnPlayPause,
                            onCheckedChange = onToggleFadeOnPlayPause,
                        )
                    }
                }
            }

            // 4. 音质选择
            if (showQuality) {
                item {
                    SettingsGroupLabel("音质选择")
                    GlassCard(cornerRadius = CloudyCorners.Pane, padding = 16.dp) {
                        Box {
                            Row(
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .clickable { showQualityMenu = true }
                                    .padding(vertical = 4.dp),
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.SpaceBetween,
                            ) {
                                Column(modifier = Modifier.weight(1f)) {
                                    Text("在线音质偏好", fontSize = 14.sp, fontWeight = FontWeight.Medium, color = c.inkPrimary)
                                    Text("实际音质取决于所选音源支持", style = MaterialTheme.typography.labelMedium, color = c.inkSecondary)
                                }
                                Row(verticalAlignment = Alignment.CenterVertically) {
                                    Text(ui.audioQuality.label, fontSize = 12.5.sp, color = c.inkSecondary)
                                    Icon(Icons.Rounded.KeyboardArrowDown, contentDescription = null, tint = c.inkMuted, modifier = Modifier.size(16.dp))
                                }
                            }
                            CloudyDropdownMenu(expanded = showQualityMenu, onDismissRequest = { showQualityMenu = false }) {
                                listOf(AudioQualityPreference.LOSSLESS_FIRST, AudioQualityPreference.HIGH_QUALITY).forEach { pref ->
                                    CloudyMenuItem(
                                        label = pref.label,
                                        icon = Icons.Rounded.HighQuality,
                                        selected = ui.audioQuality == pref,
                                        onClick = {
                                            showQualityMenu = false
                                            onSelectAudioQuality(pref)
                                        },
                                    )
                                }
                            }
                        }
                    }
                }
            }

            // 5. 歌词与显示
            if (showLyrics) {
                item {
                    SettingsGroupLabel("歌词与显示")
                    GlassCard(cornerRadius = CloudyCorners.Pane, padding = 16.dp) {
                        SettingsSwitchRow(
                            title = "桌面悬浮歌词",
                            subtitle = if (hasOverlayPermission) {
                                "在桌面与其他应用上方显示实时歌词，默认关闭"
                            } else {
                                "按需开启时才会申请系统悬浮窗权限"
                            },
                            checked = floatingLyricsConfig.enabled,
                            onCheckedChange = { wantEnable ->
                                if (wantEnable && !hasOverlayPermission) {
                                    onRequestOverlayPermission()
                                } else {
                                    onUpdateFloatingLyrics(floatingLyricsConfig.copy(enabled = wantEnable))
                                }
                            },
                        )

                        if (floatingLyricsConfig.enabled || hasOverlayPermission) {
                            HorizontalDivider(modifier = Modifier.padding(vertical = 11.dp), color = c.hairline)
                            SettingsSwitchRow(
                                title = "双行歌词显示",
                                subtitle = "同时显示当前句与下一句或翻译",
                                checked = floatingLyricsConfig.twoLines,
                                onCheckedChange = { onUpdateFloatingLyrics(floatingLyricsConfig.copy(twoLines = it)) },
                            )
                            HorizontalDivider(modifier = Modifier.padding(vertical = 11.dp), color = c.hairline)
                            SettingsSwitchRow(
                                title = "优先显示歌词翻译",
                                subtitle = null,
                                checked = floatingLyricsConfig.showTranslation,
                                onCheckedChange = { onUpdateFloatingLyrics(floatingLyricsConfig.copy(showTranslation = it)) },
                            )
                            HorizontalDivider(modifier = Modifier.padding(vertical = 11.dp), color = c.hairline)
                            SettingsSwitchRow(
                                title = "暂停播放时自动隐藏",
                                subtitle = null,
                                checked = floatingLyricsConfig.hideWhenPaused,
                                onCheckedChange = { onUpdateFloatingLyrics(floatingLyricsConfig.copy(hideWhenPaused = it)) },
                            )
                            HorizontalDivider(modifier = Modifier.padding(vertical = 11.dp), color = c.hairline)
                            SettingsSwitchRow(
                                title = "锁定悬浮窗位置（防误触）",
                                subtitle = null,
                                checked = floatingLyricsConfig.locked,
                                onCheckedChange = { onUpdateFloatingLyrics(floatingLyricsConfig.copy(locked = it)) },
                            )
                            HorizontalDivider(modifier = Modifier.padding(vertical = 11.dp), color = c.hairline)
                            Row(
                                modifier = Modifier.fillMaxWidth(),
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.SpaceBetween,
                            ) {
                                Text("字号", fontSize = 13.5.sp, fontWeight = FontWeight.Medium, color = c.inkPrimary)
                                Row(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                                    listOf(14f to "小", 16f to "标准", 19f to "大", 22f to "特大").forEach { (sz, lbl) ->
                                        val active = kotlin.math.abs(floatingLyricsConfig.fontSizeSp - sz) < 0.8f
                                        SettingsMiniChip(label = lbl, selected = active) {
                                            onUpdateFloatingLyrics(floatingLyricsConfig.copy(fontSizeSp = sz))
                                        }
                                    }
                                }
                            }
                            Spacer(Modifier.height(10.dp))
                            Row(
                                modifier = Modifier.fillMaxWidth(),
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.SpaceBetween,
                            ) {
                                Text("不透明度", fontSize = 13.5.sp, fontWeight = FontWeight.Medium, color = c.inkPrimary)
                                Row(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                                    listOf(0.55f to "55%", 0.75f to "75%", 0.88f to "88%", 1.0f to "100%").forEach { (a, lbl) ->
                                        val active = kotlin.math.abs(floatingLyricsConfig.alpha - a) < 0.06f
                                        SettingsMiniChip(label = lbl, selected = active) {
                                            onUpdateFloatingLyrics(floatingLyricsConfig.copy(alpha = a))
                                        }
                                    }
                                }
                            }
                            Spacer(Modifier.height(10.dp))
                            Text("歌词颜色", fontSize = 13.5.sp, color = c.inkPrimary)
                            Spacer(Modifier.height(6.dp))
                            Row(Modifier.horizontalScroll(rememberScrollState()), horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                                listOf("白色" to "#FFFFFF", "薄荷" to "#89EBCB", "暖黄" to "#FFDB88", "粉色" to "#FFABCC").forEach { (label, hex) ->
                                    SettingsMiniChip(label, floatingLyricsConfig.textColorHex == hex) {
                                        onUpdateFloatingLyrics(floatingLyricsConfig.copy(textColorHex = hex))
                                    }
                                }
                            }
                        }
                    }
                }
            }

            // 6. 下载与存储
            if (showDownload) {
                item {
                    SettingsGroupLabel("下载与存储")
                    GlassCard(cornerRadius = CloudyCorners.Pane, padding = 16.dp) {
                        SettingsLinkRow(
                            title = "下载与缓存管理",
                            subtitle = "下载目录、Wi-Fi 限制、任务队列与缓存清理",
                            onClick = onOpenDownloads,
                        )
                    }
                }
            }

            // 7. 本地音乐管理
            if (showLocal) {
                item {
                    SettingsGroupLabel("本地音乐管理")
                    GlassCard(cornerRadius = CloudyCorners.Pane, padding = 16.dp) {
                        SettingsLinkRow(
                            title = "扫描目录与规则管理",
                            subtitle = "管理授权目录、排除目录与最短音频时长",
                            onClick = onOpenScanManage,
                        )
                        HorizontalDivider(modifier = Modifier.padding(vertical = 11.dp), color = c.hairline)
                        SettingsLinkRow(
                            title = "智能查重与曲库整理",
                            subtitle = "按音频指纹与元数据识别重复曲目并安全清理",
                            onClick = onOpenSmartDuplicates,
                        )
                        HorizontalDivider(modifier = Modifier.padding(vertical = 11.dp), color = c.hairline)
                        SettingsLinkRow(
                            title = "失效与重复歌曲体检",
                            subtitle = "快速检测缺失本地文件与疑似重复项",
                            onClick = onScanBrokenAndDuplicates,
                        )
                    }
                }
            }

            // 8. 私人云与同步
            if (showCloudSync) {
                item {
                    SettingsGroupLabel("私人云与同步")
                    GlassCard(cornerRadius = CloudyCorners.Pane, padding = 16.dp) {
                        SettingsLinkRow(
                            title = "私人云同步范围与策略",
                            subtitle = if (cloudConnected) "配置同步内容、自动同步与冲突副本" else "连接私人云后可与桌面端双向同步",
                            onClick = onOpenPrivateCloud,
                        )
                        HorizontalDivider(modifier = Modifier.padding(vertical = 11.dp), color = c.hairline)
                        SettingsLinkRow(
                            title = "个人备份与换机恢复",
                            subtitle = "本地恢复点与云端配置备份（不含凭据与本机路径）",
                            onClick = onOpenCloudBackup,
                        )
                    }
                }
            }

            // 9. 音源管理
            if (showSources) {
                item {
                    SettingsGroupLabel("音源管理")
                    GlassCard(cornerRadius = CloudyCorners.Pane, padding = 16.dp) {
                        Row(
                            modifier = Modifier
                                .fillMaxWidth()
                                .clickable(onClick = onOpenSources)
                                .padding(vertical = 4.dp),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.SpaceBetween,
                        ) {
                            Column(Modifier.weight(1f)) {
                                Text("音源管理", fontSize = 14.sp, fontWeight = FontWeight.Medium, color = c.inkPrimary)
                                Text("管理已导入的声明式音源扩展", style = MaterialTheme.typography.labelMedium, color = c.inkSecondary)
                            }
                            Row(verticalAlignment = Alignment.CenterVertically) {
                                Text(
                                    text = if (enabledSources > 0) "$enabledSources 个已启用" else "未启用",
                                    fontSize = 12.5.sp,
                                    color = c.inkSecondary,
                                )
                                Icon(Icons.Rounded.ChevronRight, contentDescription = null, tint = c.inkMuted, modifier = Modifier.size(16.dp))
                            }
                        }
                    }
                }
            }

            // 10. 推荐与听歌记录
            if (showRecommend) {
                item {
                    SettingsGroupLabel("推荐与听歌记录")
                    GlassCard(cornerRadius = CloudyCorners.Pane, padding = 16.dp) {
                        SettingsLinkRow(
                            title = "推荐偏好管理",
                            subtitle = "个性化开关、行为记录控制与不喜欢/少推列表",
                            onClick = onOpenRecommendPrefs,
                        )
                        HorizontalDivider(modifier = Modifier.padding(vertical = 11.dp), color = c.hairline)
                        SettingsLinkRow(
                            title = "听歌统计与聆听报告",
                            subtitle = "完全本地离线统计常听歌曲、歌手、时段与时长",
                            onClick = onOpenListeningStats,
                        )
                    }
                }
            }

            // 11. 系统与快捷操作
            if (showSystem) {
                item {
                    SettingsGroupLabel("系统与快捷操作")
                    GlassCard(cornerRadius = CloudyCorners.Pane, padding = 16.dp) {
                        SettingsSwitchRow(
                            title = "蓝牙重连后自动续播",
                            subtitle = "默认关闭，防止未经允许外放音乐",
                            checked = resumeOnBluetoothReconnect,
                            onCheckedChange = onToggleResumeOnBluetoothReconnect,
                        )
                        HorizontalDivider(modifier = Modifier.padding(vertical = 11.dp), color = c.hairline)
                        Column(Modifier.fillMaxWidth()) {
                            Text("桌面小组件与快捷方式", fontSize = 14.sp, fontWeight = FontWeight.Medium, color = c.inkPrimary)
                            Text(
                                text = "可在系统桌面添加 Cloudy 播放小组件；长按应用图标或在「我的」管理歌单中固定歌单快捷方式",
                                style = MaterialTheme.typography.labelMedium,
                                color = c.inkSecondary,
                            )
                        }
                        HorizontalDivider(modifier = Modifier.padding(vertical = 11.dp), color = c.hairline)
                        Row(
                            modifier = Modifier.fillMaxWidth(),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.SpaceBetween,
                        ) {
                            Column(Modifier.weight(1f)) {
                                Text("Android Auto 车载支持", fontSize = 14.sp, fontWeight = FontWeight.Medium, color = c.inkPrimary)
                                Text(
                                    text = "已接入 Media3 车载媒体浏览服务，连接车机后自动可用",
                                    style = MaterialTheme.typography.labelMedium,
                                    color = c.inkSecondary,
                                )
                            }
                            Text(
                                text = "已就绪",
                                fontSize = 12.sp,
                                fontWeight = FontWeight.SemiBold,
                                color = c.emerald,
                            )
                        }
                    }
                }
            }

            // 12. 隐私、安全与关于
            if (showAbout) {
                item {
                    SettingsGroupLabel("隐私、安全与关于")
                    GlassCard(cornerRadius = CloudyCorners.Pane, padding = 16.dp) {
                        Column(Modifier.fillMaxWidth()) {
                            Text("隐私与离线边界", fontSize = 14.sp, fontWeight = FontWeight.SemiBold, color = c.inkPrimary)
                            Spacer(Modifier.height(3.dp))
                            Text(
                                text = "听歌记录、推荐计算与本地曲库完全在设备端离线运行；私人云凭据本地加密保存，备份与同步绝不上传凭据或本地绝对路径。",
                                style = MaterialTheme.typography.bodyMedium,
                                color = c.inkSecondary,
                            )
                        }
                        HorizontalDivider(modifier = Modifier.padding(vertical = 12.dp), color = c.hairline)
                        Row(verticalAlignment = Alignment.CenterVertically) {
                            CloudyBrandIcon(size = 42.dp, cornerRadius = 12.dp)
                            Spacer(Modifier.width(12.dp))
                            Column {
                                Text("Cloudy", fontSize = 14.5.sp, fontWeight = FontWeight.Bold, color = c.inkPrimary)
                                Text("v1.0.0 · Android · GNU AGPL v3", style = MaterialTheme.typography.labelMedium, color = c.inkSecondary)
                            }
                        }
                        Spacer(Modifier.height(10.dp))
                        Text(
                            text = "保留原作 Cloudy / Cloudy Independent 与各贡献者署名。完全离线独立可用，私人云始终可选。",
                            style = MaterialTheme.typography.bodyMedium,
                            color = c.inkSecondary,
                        )
                    }
                }
            }
        }
    }
}

@Composable
private fun SettingsGroupLabel(text: String) {
    val c = CloudyTheme.colors
    Text(
        text = text,
        fontSize = 12.sp,
        fontWeight = FontWeight.SemiBold,
        color = c.inkSecondary,
        modifier = Modifier.padding(start = 4.dp, bottom = 6.dp),
    )
}

@Composable
private fun SettingsLinkRow(
    title: String,
    subtitle: String?,
    onClick: () -> Unit,
) {
    val c = CloudyTheme.colors
    Row(
        modifier = Modifier
            .fillMaxWidth()
            .clickable(onClick = onClick)
            .padding(vertical = 4.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.SpaceBetween,
    ) {
        Column(Modifier.weight(1f)) {
            Text(title, fontSize = 14.sp, fontWeight = FontWeight.Medium, color = c.inkPrimary)
            if (!subtitle.isNullOrBlank()) {
                Text(subtitle, style = MaterialTheme.typography.labelMedium, color = c.inkSecondary)
            }
        }
        Icon(Icons.Rounded.ChevronRight, contentDescription = null, tint = c.inkMuted, modifier = Modifier.size(16.dp))
    }
}

@Composable
private fun SettingsSwitchRow(
    title: String,
    subtitle: String?,
    checked: Boolean,
    onCheckedChange: (Boolean) -> Unit,
) {
    val c = CloudyTheme.colors
    Row(
        modifier = Modifier.fillMaxWidth(),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.SpaceBetween,
    ) {
        Column(Modifier.weight(1f).padding(end = 10.dp)) {
            Text(title, fontSize = 14.sp, fontWeight = FontWeight.Medium, color = c.inkPrimary)
            if (!subtitle.isNullOrBlank()) {
                Text(subtitle, style = MaterialTheme.typography.labelMedium, color = c.inkSecondary)
            }
        }
        CloudySwitch(
            checked = checked,
            onCheckedChange = onCheckedChange,
        )
    }
}

@Composable
private fun SettingsMiniChip(
    label: String,
    selected: Boolean,
    onClick: () -> Unit,
) {
    val c = CloudyTheme.colors
    Box(
        modifier = Modifier
            .clip(CircleShape)
            .background(if (selected) c.accent else c.hoverVeil)
            .clickable(onClick = onClick)
            .padding(horizontal = 10.dp, vertical = 5.dp),
    ) {
        Text(
            text = label,
            fontSize = 11.5.sp,
            fontWeight = FontWeight.SemiBold,
            color = if (selected) c.accentOnSolid else c.inkPrimary,
        )
    }
}

@Composable
private fun MaterialPreviewCard(
    material: SurfaceMaterial,
    selected: Boolean,
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
) {
    val c = CloudyTheme.colors
    val shape = RoundedCornerShape(10.dp)
    val boxMod = when (material) {
        SurfaceMaterial.SOLID -> Modifier.background(c.segTrack, shape)
        SurfaceMaterial.FROSTED -> Modifier.background(c.accentSoft, shape)
        SurfaceMaterial.LIQUID -> Modifier.background(
            Brush.linearGradient(listOf(c.accentSoft, c.accentGlow)),
            shape,
        )
    }
    val barColor = when (material) {
        SurfaceMaterial.SOLID -> c.inkPrimary.copy(alpha = 0.28f)
        SurfaceMaterial.FROSTED -> c.accent.copy(alpha = 0.42f)
        SurfaceMaterial.LIQUID -> Color.White.copy(alpha = 0.78f)
    }

    Column(
        modifier = modifier.clickable(onClick = onClick),
        horizontalAlignment = Alignment.CenterHorizontally,
    ) {
        Column(
            modifier = Modifier
                .fillMaxWidth()
                .height(48.dp)
                .clip(shape)
                .then(boxMod)
                .border(
                    width = if (selected) 1.6.dp else 1.dp,
                    color = if (selected) c.accent else c.hairline,
                    shape = shape,
                )
                .padding(8.dp),
            verticalArrangement = Arrangement.SpaceBetween,
        ) {
            Box(
                modifier = Modifier
                    .width(22.dp)
                    .height(4.dp)
                    .clip(CircleShape)
                    .background(barColor),
            )
            Box(
                modifier = Modifier
                    .fillMaxWidth()
                    .height(6.dp)
                    .clip(CircleShape)
                    .background(barColor.copy(alpha = 0.65f)),
            )
        }
        Spacer(Modifier.height(5.dp))
        Text(
            text = material.label,
            fontSize = 11.sp,
            fontWeight = if (selected) FontWeight.Bold else FontWeight.Medium,
            color = if (selected) c.inkPrimary else c.inkSecondary,
        )
    }
}
