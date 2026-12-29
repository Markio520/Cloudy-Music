package com.markio520.cloudymusic.ui.screens

import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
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
import androidx.compose.ui.graphics.Shadow
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.selected
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.markio520.cloudymusic.model.KaraokeStyle
import com.markio520.cloudymusic.model.LyricDisplayMode
import com.markio520.cloudymusic.model.LyricMotionStyle
import com.markio520.cloudymusic.model.LyricsUserPrefs
import com.markio520.cloudymusic.overlay.FloatingLyricsConfig
import com.markio520.cloudymusic.overlay.FloatingStyle
import com.markio520.cloudymusic.ui.components.CloudySlider
import com.markio520.cloudymusic.ui.components.CloudySwitch
import com.markio520.cloudymusic.ui.components.withTapFeedback
import com.markio520.cloudymusic.ui.components.DesktopSegmentedControl
import com.markio520.cloudymusic.ui.components.GroupCard
import com.markio520.cloudymusic.ui.components.GroupHeader
import com.markio520.cloudymusic.ui.components.GroupNote
import com.markio520.cloudymusic.ui.components.GroupRow
import com.markio520.cloudymusic.ui.components.PageTitle
import com.markio520.cloudymusic.ui.components.PageTopBar
import com.markio520.cloudymusic.ui.components.sideInsets
import com.markio520.cloudymusic.ui.player.LyricStyleSheet
import com.markio520.cloudymusic.ui.theme.CloudyTheme
import com.markio520.cloudymusic.ui.theme.CloudyType
import kotlin.math.abs
import kotlin.math.roundToInt

@Composable
private fun LyricsPage(title: String, onBack: () -> Unit, content: @Composable () -> Unit) {
    Column(
        Modifier.fillMaxSize().background(CloudyTheme.colors.background).statusBarsPadding().sideInsets()
            .navigationBarsPadding().verticalScroll(rememberScrollState()).padding(bottom = 36.dp),
    ) {
        PageTopBar(onBack = onBack)
        PageTitle(title)
        Spacer(Modifier.height(16.dp))
        content()
    }
}

/** 设置 → 歌词: how lyrics look in the player. */
@Composable
fun LyricsSettingsScreen(
    prefs: LyricsUserPrefs,
    onBack: () -> Unit,
    onSetDisplayMode: (LyricDisplayMode) -> Unit,
    onSetFontScale: (Float) -> Unit,
    onSetCentered: (Boolean) -> Unit,
    onSetKaraokeStyle: (KaraokeStyle) -> Unit,
    onSetMotionStyle: (String) -> Unit = {},
) = LyricsPage("歌词", onBack) {
    var picking by remember { mutableStateOf(false) }
    if (picking) LyricStyleSheet(prefs, onSave = onSetMotionStyle, onDismiss = { picking = false })
    GroupCard {
        ChoiceRow(title = "显示内容") {
            DesktopSegmentedControl(LyricDisplayMode.entries.map { it to it.label }, prefs.displayMode, onSetDisplayMode)
        }
        ChoiceRow(title = "对齐", divider = true) {
            DesktopSegmentedControl(listOf(false to "靠左", true to "居中"), prefs.centered, onSetCentered)
        }
        GroupRow(
            title = "歌词动效", value = LyricMotionStyle.fromStorage(prefs.motionStyle).label, divider = true,
            onClick = { picking = true },
        )
        // 整行亮起, switched on in the player, overrides it.
        if (!prefs.wholeLine) ChoiceRow(title = "逐字动效", divider = true) {
            DesktopSegmentedControl(KaraokeStyle.entries.map { it to it.label }, prefs.karaokeStyle, onSetKaraokeStyle)
        }
        GroupRow(title = "字号", value = "${(prefs.fontScale * 100).roundToInt()}%", divider = true)
        CloudySlider(
            value = prefs.fontScale,
            onValueChange = { onSetFontScale(it.coerceIn(0.8f, 1.5f)) },
            valueRange = 0.8f..1.5f,
            modifier = Modifier.padding(horizontal = 16.dp).semantics { contentDescription = "歌词字号" },
        )
        Spacer(Modifier.height(8.dp))
    }
    GroupNote("时间偏移、本地歌词和重新匹配针对单首歌，在播放页的「更多 → 歌词」里。")
}

private val floatingSizes = listOf(14f to "小", 16f to "中", 19f to "大", 22f to "特大")
private val floatingAlphas = listOf(0.55f to "55%", 0.75f to "75%", 0.88f to "88%", 1.0f to "100%")
private val floatingColors = listOf("#FFFFFF" to "白色", "#89EBCB" to "薄荷", "#FFDB88" to "暖黄", "#FFABCC" to "粉色")

/** 设置 → 桌面歌词. */
@Composable
fun DesktopLyricsScreen(
    config: FloatingLyricsConfig,
    hasOverlayPermission: Boolean,
    onUpdate: (FloatingLyricsConfig) -> Unit,
    onRequestPermission: () -> Unit,
    onBack: () -> Unit,
) = LyricsPage("桌面歌词", onBack) {
    FloatingPreview(config)
    Spacer(Modifier.height(16.dp))
    val on = config.enabled && hasOverlayPermission
    GroupCard {
        @Composable
        fun toggle(title: String, checked: Boolean, divider: Boolean = true, change: (Boolean) -> Unit) = GroupRow(
            title = title,
            divider = divider,
            onClick = withTapFeedback { change(!checked) },
            chevron = false,
            trailing = { CloudySwitch(checked = checked, onCheckedChange = change) },
        )
        toggle("显示桌面歌词", on, divider = false) { want ->
            if (want && !hasOverlayPermission) onRequestPermission() else onUpdate(config.copy(enabled = want))
        }
        toggle("锁定位置（防误触）", config.locked) { onUpdate(config.copy(locked = it)) }
        toggle("两行", config.twoLines) { onUpdate(config.copy(twoLines = it)) }
        toggle("显示翻译", config.showTranslation) { onUpdate(config.copy(showTranslation = it)) }
        toggle("暂停时隐藏", config.hideWhenPaused) { onUpdate(config.copy(hideWhenPaused = it)) }
    }
    if (!hasOverlayPermission) GroupNote("打开时需要授予「显示在其他应用上层」权限。")
    GroupHeader("样式")
    GroupCard {
        ChoiceRow(title = "样式") {
            DesktopSegmentedControl(
                FloatingStyle.entries.map { it to it.label.removeSuffix("胶囊") }, config.style,
                { onUpdate(config.copy(style = it)) },
            )
        }
        ChoiceRow(title = "字号", divider = true) {
            DesktopSegmentedControl(
                floatingSizes, floatingSizes.minBy { abs(it.first - config.fontSizeSp) }.first,
                { onUpdate(config.copy(fontSizeSp = it)) },
            )
        }
        ChoiceRow(title = "不透明度", divider = true) {
            DesktopSegmentedControl(
                floatingAlphas, floatingAlphas.minBy { abs(it.first - config.alpha) }.first,
                { onUpdate(config.copy(alpha = it)) },
            )
        }
        ChoiceRow(title = "颜色", divider = true) {
            Row(Modifier.horizontalScroll(rememberScrollState())) {
                floatingColors.forEach { (hex, label) ->
                    val active = hex == config.textColorHex
                    Box(
                        Modifier.size(48.dp).clip(CircleShape)
                            .clickable(role = Role.RadioButton) { onUpdate(config.copy(textColorHex = hex)) }
                            .semantics {
                                contentDescription = label
                                selected = active
                            }
                            .padding(10.dp).clip(CircleShape)
                            .background(if (active) CloudyTheme.colors.accent else CloudyTheme.colors.hairline)
                            .padding(if (active) 3.dp else 1.dp).clip(CircleShape)
                            .background(Color(android.graphics.Color.parseColor(hex))),
                    )
                }
            }
        }
    }
}

/** What the window on the home screen will look like, over a wallpaper-like backdrop. */
@Composable
private fun FloatingPreview(config: FloatingLyricsConfig) {
    Box(
        Modifier.padding(horizontal = 20.dp).fillMaxWidth().height(112.dp).clip(RoundedCornerShape(20.dp))
            .background(Brush.linearGradient(listOf(Color(0xFF2E6F86), Color(0xFF9FC3D6), Color(0xFF24365C))))
            .semantics { contentDescription = "桌面歌词预览：${config.style.label}" },
        contentAlignment = Alignment.Center,
    ) {
        val color = Color(config.shownTextColor())
        val shadow = if (config.style == FloatingStyle.OUTLINE) Shadow(Color.Black, blurRadius = 10f) else null
        Column(
            Modifier.clip(RoundedCornerShape(12.dp)).background(Color(config.style.capsule.toInt()))
                .padding(horizontal = 14.dp, vertical = 8.dp),
            horizontalAlignment = Alignment.CenterHorizontally,
        ) {
            Text(
                "夜航星 替我照亮归途", color = color.copy(alpha = config.alpha),
                fontSize = config.fontSizeSp.sp, style = TextStyle(shadow = shadow),
            )
            if (config.twoLines) Text(
                "穿过漫长的夜", color = color.copy(alpha = config.alpha * 0.82f),
                fontSize = (config.fontSizeSp - 2.5f).coerceAtLeast(11f).sp, style = TextStyle(shadow = shadow),
            )
        }
    }
}
