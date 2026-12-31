package com.markio520.cloudymusic.ui.screens

import androidx.lifecycle.compose.collectAsStateWithLifecycle
import com.markio520.cloudymusic.playback.SleepTimerState
import kotlinx.coroutines.flow.StateFlow
import com.markio520.cloudymusic.model.TapSongMode
import com.markio520.cloudymusic.playback.wasKilledWhilePlaying
import androidx.compose.ui.platform.LocalContext
import android.provider.Settings
import android.content.Intent
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.draw.drawBehind
import androidx.compose.foundation.background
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
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.imePadding
import androidx.compose.ui.platform.LocalFocusManager
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.text.BasicTextField
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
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
import com.markio520.cloudymusic.model.AudioQualityPreference
import com.markio520.cloudymusic.model.PlayerStageStyle
import com.markio520.cloudymusic.model.SurfaceMaterial
import com.markio520.cloudymusic.model.ThemePreference
import com.markio520.cloudymusic.ui.MainUiState
import com.markio520.cloudymusic.ui.components.CloudyMenuSheet
import com.markio520.cloudymusic.ui.components.ChoiceSheet
import com.markio520.cloudymusic.ui.components.CloudyIcons
import com.markio520.cloudymusic.ui.components.CloudyMenuItem
import com.markio520.cloudymusic.ui.components.CloudySwitch
import com.markio520.cloudymusic.ui.components.withTapFeedback
import com.markio520.cloudymusic.ui.components.DesktopSegmentedControl
import com.markio520.cloudymusic.ui.components.GroupCard
import com.markio520.cloudymusic.ui.components.GroupHeader
import com.markio520.cloudymusic.ui.components.GroupRow
import com.markio520.cloudymusic.ui.components.PageTitle
import com.markio520.cloudymusic.ui.components.PageTopBar
import com.markio520.cloudymusic.ui.components.TopMistHeight
import com.markio520.cloudymusic.ui.components.drawTopMist
import com.markio520.cloudymusic.ui.components.sideInsets
import com.markio520.cloudymusic.ui.player.sceneLabel
import com.markio520.cloudymusic.ui.theme.CloudyTheme
import com.markio520.cloudymusic.ui.theme.CloudyType

/** Every row of 设置 with the words the search field finds it by; the group title always counts too. */
internal enum class SettingsRow(val group: String, vararg val words: String) {
    CLOUD("账号", "私人云", "配对", "设备", "授权", "登录", "同步", "备份", "恢复"),
    THEME("外观", "浅色", "深色", "系统", "深色模式", "浅色模式", "夜间模式"),
    ACCENT("外观", "主题色", "颜色"),
    MATERIAL("外观", "材质", "纯色", "磨砂", "玻璃"),
    SCENE("外观", "场景", "换场景", "背景", "壁纸"),
    ANIMATION("外观", "界面动画", "动效", "精简"),
    FONT_SIZE("外观", "字号", "字体大小", "缩放"),
    FONT("外观", "字体", "导入"),
    ICON("外观", "应用图标"),
    TAP("播放", "单击歌曲", "按场景", "插播", "替换列表"),
    STAGE("播放", "播放页默认舞台", "黑胶", "歌词"),
    SWIPE("播放", "左右滑动切歌"),
    FADE("播放", "播放暂停淡入淡出", "渐变"),
    AUDIO("播放", "音效", "高级音频", "ReplayGain", "响度", "交叉渐变", "无缝", "均衡器"),
    BATTERY("播放", "后台耗电限制", "电池", "后台保活", "省电"),
    QUALITY("播放", "在线音质", "无损", "高品质", "Hi-Res"),
    FAILOVER("播放", "无法播放时换源", "换源", "音源"),
    ISLAND("高级", "悬浮岛检查", "超级岛", "灵动", "通知"),
    LYRICS("歌词", "翻译", "逐字", "居中"),
    DESKTOP_LYRICS("歌词", "桌面歌词", "悬浮歌词"),
    SLEEP("播放", "定时关闭", "睡眠定时"),
    WIDGET("播放", "桌面小组件", "添加"),
    CACHE("存储", "下载与缓存", "清理缓存", "清除缓存"),
    ABOUT("关于", "开源许可", "版本", "检查更新", "AGPL", "隐私政策", "用户协议"),
    DIAGNOSTICS("高级与诊断", "导出诊断", "反馈", "日志", "问题"),
    ;

    companion object {
        // Keep direct search results for shortcuts already present on 我的 and 音源管理.
        private val searchOnly = setOf(CLOUD, CACHE)

        fun visible(query: String): Set<SettingsRow> = if (query.isBlank()) entries.toSet() - searchOnly else matching(query)

        fun matching(query: String): Set<SettingsRow> {
            val q = query.trim()
            return entries.filter { row -> (row.words.asList() + row.group).any { it.contains(q, ignoreCase = true) } }.toSet()
        }
    }
}

/** Settings links to its groups from one home page; a search shows the controls themselves. */
@Composable
private fun SleepTimerSettingRow(
    sleepSummary: String?,
    sleepTimerFlow: StateFlow<SleepTimerState>?,
    onOpenSleepTimer: () -> Unit,
) {
    val live = sleepTimerFlow?.collectAsStateWithLifecycle()?.value
    val value = if (live != null) {
        if (live.active) live.summaryText else "关闭"
    } else {
        sleepSummary ?: "关闭"
    }
    GroupRow(title = "定时关闭", value = value, onClick = onOpenSleepTimer)
}

@Composable
fun SettingsScreen(
    ui: MainUiState,
    onBack: () -> Unit,
    onSelectTheme: (ThemePreference) -> Unit,
    onSelectAccent: (AccentPreset) -> Unit,
    onSelectMaterial: (SurfaceMaterial) -> Unit,
    onOpenScenePicker: () -> Unit,
    onSelectStageStyle: (PlayerStageStyle) -> Unit,
    onToggleSwipeToSkip: (Boolean) -> Unit,
    onSetTapSongMode: (TapSongMode) -> Unit,
    fadeOnPlayPause: Boolean,
    onSetFadeOnPlayPause: (Boolean) -> Unit,
    onOpenPrivateCloud: () -> Unit,
    onOpenProAudio: () -> Unit = {},
    onOpenAbout: () -> Unit = {},
    onExportDiagnostics: () -> Unit = {},
    cacheBytes: Long? = null,
    onOpenStorage: () -> Unit = {},
    /** What the running sleep timer says, null when none runs. */
    sleepSummary: String? = null,
    /** Live sleep timer stream; when provided, only the timer row subscribes so outer screens do not recompose at 1Hz. */
    sleepTimerFlow: StateFlow<SleepTimerState>? = null,
    onOpenSleepTimer: () -> Unit = {},
    desktopLyricsOn: Boolean = false,
    onOpenDesktopLyrics: () -> Unit = {},
    onAddWidget: () -> Unit = {},
    onPickAccent: (Long) -> Unit = {},
    onSetAudioQuality: (AudioQualityPreference) -> Unit = {},
    onSetSourceFailover: (Boolean) -> Unit = {},
    onOpenLyricsSettings: () -> Unit = {},
    onMessage: (String) -> Unit = {},
) {
    val c = CloudyTheme.colors
    var searchQuery by rememberSaveable { mutableStateOf("") }
    var page by rememberSaveable { mutableStateOf(SettingsPage.MAIN) }
    val lists = SettingsPage.entries.map { rememberLazyListState() }
    val focus = LocalFocusManager.current
    val leaveSearchOrPage = {
        if (page != SettingsPage.MAIN) {
            page = SettingsPage.MAIN
        } else if (searchQuery.isNotEmpty()) {
            searchQuery = ""
            focus.clearFocus()
        } else onBack()
    }
    androidx.activity.compose.BackHandler(enabled = page != SettingsPage.MAIN || searchQuery.isNotEmpty(), onBack = leaveSearchOrPage)
    var showStageMenu by rememberSaveable { mutableStateOf(false) }
    var showQualityMenu by rememberSaveable { mutableStateOf(false) }
    var showAccentPicker by rememberSaveable { mutableStateOf(false) }
    var showIslandHelp by rememberSaveable { mutableStateOf(false) }

    val cloudConnected = ui.cloudDevice != null
    val profile = ui.accountProfile

    val context = LocalContext.current
    val killed = remember { wasKilledWhilePlaying(context) }
    // The home page only links to the groups; a search shows the controls themselves.
    val home = page == SettingsPage.MAIN && searchQuery.isBlank()
    val shown = remember(searchQuery, page) {
        when (page) {
            SettingsPage.MAIN -> if (searchQuery.isBlank()) emptySet() else SettingsRow.matching(searchQuery)
            SettingsPage.APPEARANCE -> setOf(
                SettingsRow.THEME, SettingsRow.ACCENT, SettingsRow.MATERIAL, SettingsRow.SCENE,
                SettingsRow.ANIMATION, SettingsRow.FONT_SIZE, SettingsRow.FONT, SettingsRow.ICON,
            )
            SettingsPage.PLAYBACK -> setOf(
                SettingsRow.TAP, SettingsRow.SWIPE, SettingsRow.STAGE, SettingsRow.QUALITY, SettingsRow.AUDIO,
                SettingsRow.FADE, SettingsRow.FAILOVER, SettingsRow.BATTERY,
            )
        }
    }
    // Cards of the playback group, in the order of the 播放 page.
    val playCard = listOf(SettingsRow.TAP, SettingsRow.SWIPE, SettingsRow.STAGE, SettingsRow.QUALITY).filter { it in shown }
    val soundCard = listOf(SettingsRow.AUDIO, SettingsRow.FADE, SettingsRow.FAILOVER).filter { it in shown }

    Column(
        modifier = Modifier
            .fillMaxSize()
            .background(c.background)
            .drawBehind { drawTopMist(c, androidx.compose.ui.geometry.Size(size.width, TopMistHeight.toPx())) }
            .statusBarsPadding().sideInsets().navigationBarsPadding().imePadding(),
    ) {
        PageTopBar(onBack = leaveSearchOrPage)
        LazyColumn(
            state = lists[page.ordinal],
            modifier = Modifier.fillMaxSize(),
            contentPadding = PaddingValues(bottom = 36.dp),
        ) {
            item(key = "head") {
                Column {
                    PageTitle(page.title)
                    if (page == SettingsPage.MAIN) SettingsSearchField(
                        value = searchQuery,
                        onValueChange = { searchQuery = it },
                        modifier = Modifier.padding(start = 20.dp, end = 20.dp, top = 12.dp),
                    )
                }
            }

            if (home) {
                item(key = "home") {
                    Spacer(Modifier.height(12.dp))
                    GroupCard {
                        GroupRow(
                            title = "外观",
                            value = "${themeLabel(ui.themePreference)} · ${ui.accentPreset.label}",
                            onClick = { page = SettingsPage.APPEARANCE },
                        )
                        GroupRow(
                            title = "播放",
                            subtitle = if (killed) "上次播放在后台中断，可检查系统限制" else null,
                            onClick = { page = SettingsPage.PLAYBACK },
                            divider = true,
                        )
                        GroupRow(title = "播放页歌词", onClick = onOpenLyricsSettings, divider = true)
                        GroupRow(
                            title = "桌面歌词",
                            value = if (desktopLyricsOn) "开启" else "关闭",
                            onClick = onOpenDesktopLyrics,
                            divider = true,
                        )
                    }
                    Spacer(Modifier.height(20.dp))
                    GroupCard {
                        SleepTimerSettingRow(sleepSummary, sleepTimerFlow, onOpenSleepTimer)
                        GroupRow(title = "桌面小组件", value = "添加", onClick = onAddWidget, divider = true)
                    }
                    Spacer(Modifier.height(20.dp))
                    GroupCard {
                        GroupRow(title = "悬浮岛", value = "检查", onClick = { showIslandHelp = true })
                        GroupRow(title = "导出诊断", onClick = onExportDiagnostics, divider = true)
                        GroupRow(title = "关于", onClick = onOpenAbout, divider = true)
                    }
                }
            } else if (shown.isEmpty()) {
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
            if (SettingsRow.CLOUD in shown) {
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
            if (listOf(SettingsRow.THEME, SettingsRow.ACCENT, SettingsRow.MATERIAL, SettingsRow.SCENE).any { it in shown }) {
                item(key = "appearance") {
                    if (page == SettingsPage.APPEARANCE) Spacer(Modifier.height(12.dp)) else GroupHeader("外观")
                    GroupCard {
                        if (SettingsRow.THEME in shown) ChoiceRow(
                            title = "外观",
                            choices = {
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
                        if (SettingsRow.ACCENT in shown) {
                            AccentSwatchRow(
                                selected = ui.accentPreset,
                                custom = Color(ui.accentCustom),
                                onSelect = { if (it == AccentPreset.CUSTOM) showAccentPicker = true else onSelectAccent(it) },
                                divider = SettingsRow.THEME in shown,
                            )
                        }
                        if (SettingsRow.MATERIAL in shown) ChoiceRow(
                            title = "材质",
                            divider = SettingsRow.THEME in shown || SettingsRow.ACCENT in shown,
                            choices = {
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
                        if (SettingsRow.SCENE in shown) GroupRow(
                            title = "场景",
                            value = sceneLabel(ui.scene),
                            divider = SettingsRow.MATERIAL in shown || SettingsRow.ACCENT in shown || SettingsRow.THEME in shown,
                            onClick = onOpenScenePicker,
                        )
                    }
                }
            }

            // 外观 → 界面
            if (listOf(SettingsRow.ANIMATION, SettingsRow.FONT_SIZE, SettingsRow.FONT, SettingsRow.ICON).any { it in shown }) {
                item(key = "interface") {
                    GroupHeader("界面")
                    GroupCard { InterfaceRows(shown, onMessage) }
                }
            }

            // 播放
            if (playCard.isNotEmpty()) {
                item(key = "playback") {
                    if (page == SettingsPage.PLAYBACK) Spacer(Modifier.height(12.dp)) else GroupHeader("播放")
                    GroupCard {
                        if (SettingsRow.TAP in shown) ChoiceRow(
                            title = "单击歌曲时",
                            choices = {
                                DesktopSegmentedControl(
                                    items = TapSongMode.entries.map { it to it.label },
                                    selected = ui.tapSongMode,
                                    onSelect = onSetTapSongMode,
                                )
                            },
                        )
                        if (SettingsRow.SWIPE in shown) {
                            SwitchRow("左右滑动切歌", ui.swipeToSkip, divider = playCard.first() != SettingsRow.SWIPE, onToggleSwipeToSkip)
                        }
                        if (SettingsRow.STAGE in shown) Box {
                            GroupRow(
                                title = "播放页默认舞台",
                                value = ui.stageStyle.label,
                                divider = playCard.first() != SettingsRow.STAGE,
                                onClick = { showStageMenu = true },
                            )
                            CloudyMenuSheet(expanded = showStageMenu, onDismissRequest = { showStageMenu = false }, title = "播放页默认舞台") {
                                PlayerStageStyle.entries.forEach { st ->
                                    CloudyMenuItem(
                                        label = st.label,
                                        icon = when (st) {
                                            PlayerStageStyle.SCENE -> CloudyIcons.Cube
                                            PlayerStageStyle.VINYL -> CloudyIcons.Disc
                                            PlayerStageStyle.LYRICS -> CloudyIcons.Lyrics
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
                        if (SettingsRow.QUALITY in shown) {
                            GroupRow(
                                title = "在线音质",
                                value = ui.audioQuality.label,
                                divider = playCard.first() != SettingsRow.QUALITY,
                                onClick = { showQualityMenu = true },
                            )
                            if (showQualityMenu) {
                                ChoiceSheet(
                                    title = "在线音质",
                                    options = (AudioQualityPreference.entries - AudioQualityPreference.STANDARD).map { it to it.label },
                                    selected = ui.audioQuality,
                                    onPick = onSetAudioQuality,
                                    onDismiss = { showQualityMenu = false },
                                )
                            }
                        }
                    }
                }
            }
            if (soundCard.isNotEmpty()) {
                item(key = "sound") {
                    GroupHeader("声音")
                    GroupCard {
                        if (SettingsRow.AUDIO in shown) GroupRow(title = "音效", onClick = onOpenProAudio)
                        if (SettingsRow.FADE in shown) {
                            SwitchRow("播放暂停淡入淡出", fadeOnPlayPause, divider = soundCard.first() != SettingsRow.FADE, onSetFadeOnPlayPause)
                        }
                        if (SettingsRow.FAILOVER in shown) {
                            SwitchRow(
                                "无法播放时换源", ui.sourceFailover,
                                divider = soundCard.first() != SettingsRow.FAILOVER, onSetSourceFailover,
                            )
                        }
                    }
                }
            }
            if (SettingsRow.BATTERY in shown) {
                item(key = "battery") {
                    Spacer(Modifier.height(20.dp))
                    GroupCard {
                        GroupRow(
                            title = "后台耗电限制",
                            subtitle = if (killed) "上次播放在后台中断，可检查系统限制" else null,
                            value = "系统设置",
                            onClick = {
                                runCatching { context.startActivity(Intent(Settings.ACTION_IGNORE_BATTERY_OPTIMIZATION_SETTINGS)) }
                                    .onFailure { onMessage("无法打开系统电池设置") }
                            },
                        )
                    }
                }
            }

            // 歌词
            if (listOf(SettingsRow.LYRICS, SettingsRow.DESKTOP_LYRICS).any { it in shown }) {
                item(key = "lyrics") {
                    GroupHeader("歌词")
                    GroupCard {
                        if (SettingsRow.LYRICS in shown) GroupRow(title = "播放页歌词", onClick = onOpenLyricsSettings)
                        if (SettingsRow.DESKTOP_LYRICS in shown) GroupRow(
                            title = "桌面歌词",
                            value = if (desktopLyricsOn) "开启" else "关闭",
                            onClick = onOpenDesktopLyrics,
                            divider = SettingsRow.LYRICS in shown,
                        )
                    }
                }
            }

            // 快捷：播放页和桌面上的东西，在设置里也进得去
            if (listOf(SettingsRow.SLEEP, SettingsRow.WIDGET).any { it in shown }) {
                item(key = "shortcuts") {
                    Spacer(Modifier.height(24.dp))
                    GroupCard {
                        if (SettingsRow.SLEEP in shown) {
                            SleepTimerSettingRow(sleepSummary, sleepTimerFlow, onOpenSleepTimer)
                        }
                        if (SettingsRow.WIDGET in shown) {
                            GroupRow(title = "桌面小组件", value = "添加", onClick = onAddWidget, divider = SettingsRow.SLEEP in shown)
                        }
                    }
                }
            }

            // 存储
            if (SettingsRow.CACHE in shown) {
                item(key = "storage") {
                    GroupHeader("存储")
                    GroupCard {
                        GroupRow(
                            title = "下载与缓存",
                            value = if (cacheBytes != null) "已用 ${formatByteSize(cacheBytes)}" else null,
                            onClick = onOpenStorage,
                        )
                    }
                }
            }

            if (SettingsRow.ABOUT in shown) {
                item(key = "about") {
                    Spacer(Modifier.height(24.dp))
                    GroupCard { GroupRow(title = "关于", onClick = onOpenAbout) }
                }
            }
            if (SettingsRow.ISLAND in shown || SettingsRow.DIAGNOSTICS in shown) {
                item(key = "diagnostics") {
                    GroupHeader("高级与诊断")
                    GroupCard {
                        if (SettingsRow.ISLAND in shown) {
                            GroupRow(title = "悬浮岛", value = "检查", onClick = { showIslandHelp = true })
                        }
                        if (SettingsRow.DIAGNOSTICS in shown) {
                            GroupRow(title = "导出诊断", onClick = onExportDiagnostics, divider = SettingsRow.ISLAND in shown)
                        }
                    }
                }
            }
        }
    }
    if (showAccentPicker) {
        CustomAccentSheet(initial = ui.accentCustom, onPick = onPickAccent, onDismiss = { showAccentPicker = false })
    }
    if (showIslandHelp) {
        IslandHelpSheet(onDismiss = { showIslandHelp = false }, onUnavailable = { onMessage("无法打开系统设置") })
    }
}

private enum class SettingsPage(val title: String) { MAIN("设置"), APPEARANCE("外观"), PLAYBACK("播放") }

private fun themeLabel(theme: ThemePreference) = when (theme) {
    ThemePreference.LIGHT -> "浅色"
    ThemePreference.DARK -> "深色"
    ThemePreference.SYSTEM -> "跟随系统"
}

/** Keep a full search touch target even when the field is empty. */
@Composable
private fun SettingsSearchField(value: String, onValueChange: (String) -> Unit, modifier: Modifier = Modifier) {
    val c = CloudyTheme.colors
    Row(
        modifier = modifier
            .fillMaxWidth()
            .heightIn(min = 48.dp)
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
                decorationBox = { editor ->
                    Box(Modifier.fillMaxWidth().heightIn(min = 48.dp), contentAlignment = Alignment.CenterStart) {
                        editor()
                    }
                },
                modifier = Modifier.fillMaxWidth().semantics { contentDescription = "搜索设置" },
            )
        }
        if (value.isNotEmpty()) {
            IconButton(onClick = { onValueChange("") }, modifier = Modifier.size(48.dp)) {
                Icon(CloudyIcons.Close, contentDescription = "清空搜索", tint = c.inkMuted, modifier = Modifier.size(15.dp))
            }
        }
    }
}

/** 24dp colour samples inside separate 48dp radio targets, in even rows of five. */
@Composable
private fun AccentSwatchRow(selected: AccentPreset, custom: Color, onSelect: (AccentPreset) -> Unit, divider: Boolean) {
    val c = CloudyTheme.colors
    val line = c.hairline
    Column(
        Modifier
            .fillMaxWidth()
            .drawBehind {
                if (!divider) return@drawBehind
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
        AccentPreset.entries.chunked(5).forEach { five ->
            Row(Modifier.fillMaxWidth()) {
                five.forEach { preset ->
                    Box(Modifier.weight(1f), contentAlignment = Alignment.Center) {
                        val active = preset == selected
                        val swatch = Color(preset.swatchHex)
                        val ring = when (preset) {
                            AccentPreset.COVER -> c.accent
                            AccentPreset.CUSTOM -> custom
                            else -> swatch
                        }
                        Box(
                            modifier = Modifier
                                .size(48.dp)
                                .semantics {
                                    contentDescription = preset.label
                                    this.selected = active
                                }
                                .clickable(role = Role.RadioButton) { onSelect(preset) }
                                .padding(12.dp)
                                .drawBehind {
                                    if (active) {
                                        // box-shadow: 0 0 0 2px var(--bg2), 0 0 0 4px <colour>
                                        drawCircle(ring, radius = size.minDimension / 2f + 4.dp.toPx())
                                        drawCircle(c.surfaceElevated.copy(alpha = 1f), radius = size.minDimension / 2f + 2.dp.toPx())
                                    }
                                }
                                .clip(CircleShape)
                                .background(
                                    when {
                                        preset == AccentPreset.COVER -> Brush.sweepGradient(
                                            listOf(Color(0xFFF2B48A), Color(0xFF2E6F86), Color(0xFF24365C), Color(0xFFE2559B), Color(0xFFF2B48A)),
                                        )
                                        // A rainbow until a colour is picked, then that colour.
                                        preset == AccentPreset.CUSTOM && !active -> Brush.sweepGradient(
                                            listOf(Color.Red, Color.Yellow, Color.Green, Color.Cyan, Color.Blue, Color.Magenta, Color.Red),
                                        )
                                        else -> SolidColor(ring)
                                    },
                                ),
                        )
                    }
                }
            }
        }
    }
}

@Composable
private fun SwitchRow(
    title: String,
    checked: Boolean,
    divider: Boolean,
    onCheckedChange: (Boolean) -> Unit,
) {
    GroupRow(
        title = title,
        divider = divider,
        onClick = withTapFeedback { onCheckedChange(!checked) },
        chevron = false,
        trailing = { CloudySwitch(checked = checked, onCheckedChange = onCheckedChange) },
    )
}

/** A row with a choice at its end. With large type the choice takes its own line, so the title is not squeezed. */
@Composable
internal fun ChoiceRow(title: String, divider: Boolean = false, choices: @Composable () -> Unit) {
    if (LocalDensity.current.fontScale <= 1.15f) {
        GroupRow(title = title, divider = divider, trailing = choices)
    } else {
        Column {
            GroupRow(title = title, divider = divider)
            Box(Modifier.fillMaxWidth().padding(start = 16.dp, end = 16.dp, bottom = 8.dp), Alignment.CenterEnd) { choices() }
        }
    }
}
