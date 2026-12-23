package com.markio520.cloudymusic.ui.screens

import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.draw.drawBehind
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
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
import com.markio520.cloudymusic.BuildConfig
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
import androidx.compose.ui.unit.dp
import com.markio520.cloudymusic.data.download.formatByteSize
import com.markio520.cloudymusic.model.AccentPreset
import com.markio520.cloudymusic.model.PlayerStageStyle
import com.markio520.cloudymusic.model.SurfaceMaterial
import com.markio520.cloudymusic.model.ThemePreference
import com.markio520.cloudymusic.ui.MainUiState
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
 * 账号 / 外观 / 播放 / 存储 as drawn — nothing else. Former extra groups were moved to their design homes
 * (悬浮歌词 → 08c 歌词, 同步范围 → 私人云, 推荐偏好 → 每日推荐 ⋯, 关于 → 设置末尾「关于」一行) or deleted.
 */
@Composable
fun SettingsScreen(
    ui: MainUiState,
    onBack: () -> Unit,
    onSelectTheme: (ThemePreference) -> Unit,
    onSelectAccent: (AccentPreset) -> Unit,
    onSelectMaterial: (SurfaceMaterial) -> Unit,
    onSelectStageStyle: (PlayerStageStyle) -> Unit,
    onToggleSwipeToSkip: (Boolean) -> Unit,
    onSetTapSongInserts: (Boolean) -> Unit,
    onOpenPrivateCloud: () -> Unit,
    onOpenProAudio: () -> Unit = {},
    cacheBytes: Long? = null,
    onClearCache: () -> Unit = {},
) {
    val c = CloudyTheme.colors
    var searchQuery by remember { mutableStateOf("") }
    var showStageMenu by remember { mutableStateOf(false) }
    var confirmClearCache by remember { mutableStateOf(false) }
    var showAboutDialog by remember { mutableStateOf(false) }

    val cloudConnected = ui.cloudDevice != null
    val profile = ui.accountProfile

    val query = searchQuery.trim().lowercase()
    fun matches(vararg keywords: String): Boolean {
        if (query.isEmpty()) return true
        return keywords.any { it.lowercase().contains(query) }
    }

    val showAccount = matches("账号", "私人云", "配对", "设备", "授权", "登录")
    val showAppearance = matches("外观", "浅色", "深色", "系统", "主题色", "材质", "纯色", "磨砂", "玻璃", "场景", "换场景", "背景")
    val showPlayback = matches(
        "播放", "单击歌曲", "插播", "替换列表", "舞台", "滑动切歌", "音效", "高级音频", "ReplayGain", "交叉渐变", "无缝", "均衡器",
    )
    val showStorage = matches("存储", "缓存", "清除")
    val showAbout = matches("关于", "许可", "版本", "AGPL", "开源")

    val anyMatched = showAccount || showAppearance || showPlayback || showStorage || showAbout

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
                    }
                }
            }

            // 播放
            if (showPlayback) {
                item(key = "playback") {
                    GroupHeader("播放")
                    GroupCard {
                        GroupRow(
                            title = "单击歌曲时",
                            trailing = {
                                DesktopSegmentedControl(
                                    items = listOf(true to "插播", false to "替换列表"),
                                    selected = ui.tapSongInserts,
                                    onSelect = onSetTapSongInserts,
                                )
                            },
                        )
                        Box {
                            GroupRow(
                                title = "播放页默认舞台",
                                value = ui.stageStyle.label,
                                divider = true,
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
                    }
                }
            }

            // 关于：设置末尾单独一行
            if (showAbout) {
                item(key = "about") {
                    Spacer(Modifier.height(20.dp))
                    GroupCard {
                        GroupRow(title = "关于", onClick = { showAboutDialog = true })
                    }
                }
            }
        }
    }

    if (showAboutDialog) {
        CloudyDialog(
            title = "Cloudy",
            subtitle = "v${BuildConfig.VERSION_NAME} · GNU AGPL v3",
            onDismissRequest = { showAboutDialog = false },
            confirmLabel = "好",
            onConfirm = { showAboutDialog = false },
            dismissLabel = null,
        ) {}
    }

    if (confirmClearCache) {
        CloudyDialog(
            title = "清除缓存？",
            subtitle = "已下载的音乐不受影响。",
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
                Icon(CloudyIcons.Close, contentDescription = "清空搜索", tint = c.inkMuted, modifier = Modifier.size(15.dp))
            }
        }
    }
}

/**
 * 主题色 row (mock 25): one `.srow` (padding 12/14, row gap 12) with label + current name, then 9 swatches
 * (28dp) spread across; the selected one gets a 2dp page-colour gap and a 2dp ring outside its bounds.
 */
@Composable
private fun AccentSwatchRow(selected: AccentPreset, onSelect: (AccentPreset) -> Unit) {
    val c = CloudyTheme.colors
    val line = c.hairline
    Column(
        Modifier
            .fillMaxWidth()
            .drawBehind {
                val y = 0.25.dp.toPx()
                drawLine(line, Offset(16.dp.toPx(), y), Offset(size.width, y), strokeWidth = 0.5.dp.toPx())
            }
            .padding(start = 16.dp, end = 16.dp, top = 12.dp, bottom = 14.dp),
    ) {
        Row(verticalAlignment = Alignment.CenterVertically) {
            Text("主题色", fontSize = CloudyType.Body, color = c.inkPrimary, modifier = Modifier.weight(1f))
            Text(selected.label, fontSize = CloudyType.Value, color = c.inkSecondary, maxLines = 1)
        }
        Spacer(Modifier.height(12.dp))
        Row(
            modifier = Modifier.fillMaxWidth(),
            horizontalArrangement = Arrangement.SpaceBetween,
        ) {
            AccentPreset.entries.forEach { preset ->
                val active = preset == selected
                val swatch = Color(preset.swatchHex)
                val ring = if (preset == AccentPreset.COVER) c.accent else swatch
                Box(
                    modifier = Modifier
                        .size(28.dp)
                        .drawBehind {
                            if (active) {
                                // box-shadow: 0 0 0 2px var(--bg2), 0 0 0 4px <colour>
                                drawCircle(ring, radius = size.minDimension / 2f + 4.dp.toPx())
                                drawCircle(c.surfaceElevated.copy(alpha = 1f), radius = size.minDimension / 2f + 2.dp.toPx())
                            }
                        }
                        .clip(CircleShape)
                        .semantics {
                            contentDescription = preset.label
                            this.selected = active
                        }
                        .clickable(role = Role.RadioButton) { onSelect(preset) }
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
