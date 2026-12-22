package com.markio520.cloudymusic.ui.screens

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
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.rounded.ArrowBack
import androidx.compose.material.icons.rounded.Album
import androidx.compose.material.icons.rounded.ChevronRight
import androidx.compose.material.icons.rounded.HighQuality
import androidx.compose.material.icons.rounded.KeyboardArrowDown
import androidx.compose.material.icons.rounded.Lyrics
import androidx.compose.material.icons.rounded.ViewInAr
import androidx.compose.material3.HorizontalDivider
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
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.markio520.cloudymusic.model.AccentPreset
import com.markio520.cloudymusic.model.AudioQualityPreference
import com.markio520.cloudymusic.model.PlayerStageStyle
import com.markio520.cloudymusic.model.SurfaceMaterial
import com.markio520.cloudymusic.model.ThemePreference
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
    onToggleSwipeDownNext: (Boolean) -> Unit,
    onOpenPrivateCloud: () -> Unit,
    onOpenQrScanner: () -> Unit,
    onOpenSources: () -> Unit,
) {
    val c = CloudyTheme.colors
    var showQualityMenu by remember { mutableStateOf(false) }
    var showStageMenu by remember { mutableStateOf(false) }

    val cloudConnected = ui.cloudDevice != null
    val profile = ui.accountProfile
    val enabledSources = remember(ui.sourcePacks) { ui.sourcePacks.count { it.enabled } }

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
                        text = "外观与设置",
                        fontSize = 20.sp,
                        fontWeight = FontWeight.ExtraBold,
                        color = c.inkPrimary,
                    )
                }
            }

            // Group 1: 主题与材质 (1:1 Desktop Port)
            item {
                SettingsGroupLabel("主题与材质")
                GlassCard(cornerRadius = CloudyCorners.Pane, padding = 16.dp) {
                    // Row 1: 外观 (浅色 / 深色 / 系统)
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

                    // Row 2: 主题色 (8 desktop presets + Cover conic wheel)
                    Row(
                        modifier = Modifier.fillMaxWidth(),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.SpaceBetween,
                    ) {
                        Text("主题色", fontSize = 14.sp, fontWeight = FontWeight.Medium, color = c.inkPrimary)
                        Row(
                            horizontalArrangement = Arrangement.spacedBy(7.dp),
                            verticalAlignment = Alignment.CenterVertically,
                        ) {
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
                                        )
                                        .clickable { onSelectAccent(preset) },
                                )
                            }
                        }
                    }

                    HorizontalDivider(modifier = Modifier.padding(vertical = 14.dp), color = c.hairline)

                    // Row 3: 3-tier Material Thumbnail Preview Cards (纯色 / 柔和磨砂 / 通透玻璃)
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

            // Group 2: 私人云与设备
            item {
                SettingsGroupLabel("私人云与设备")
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
                                text = if (cloudConnected) "Cloudy Server · 家庭节点" else "未连接私人云",
                                fontSize = 14.sp,
                                fontWeight = FontWeight.SemiBold,
                                color = c.inkPrimary,
                            )
                            Spacer(Modifier.height(2.dp))
                            val statusMeta = if (cloudConnected) {
                                val quota = if (profile != null && profile.deviceLimit > 0) {
                                    "${profile.deviceCount}/${profile.deviceLimit} 台已授权设备"
                                } else {
                                    "${profile?.deviceCount ?: 1} 台已授权设备"
                                }
                                "● 已同步 · $quota"
                            } else {
                                "离线独立运行 · 可随时按需配对"
                            }
                            Text(
                                text = statusMeta,
                                style = MaterialTheme.typography.labelMedium,
                                color = if (cloudConnected) c.emerald else c.inkSecondary,
                            )
                        }
                        Box(
                            modifier = Modifier
                                .clip(CircleShape)
                                .background(c.hoverVeil)
                                .clickable(onClick = onOpenPrivateCloud)
                                .padding(horizontal = 12.dp, vertical = 6.dp),
                        ) {
                            Text("管理", fontSize = 12.sp, fontWeight = FontWeight.SemiBold, color = c.inkPrimary)
                        }
                    }

                    HorizontalDivider(modifier = Modifier.padding(vertical = 12.dp), color = c.hairline)

                    Row(
                        modifier = Modifier
                            .fillMaxWidth()
                            .clickable(onClick = onOpenQrScanner)
                            .padding(vertical = 4.dp),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.SpaceBetween,
                    ) {
                        Text("扫码配对 / 6 位短期码", fontSize = 14.sp, fontWeight = FontWeight.Medium, color = c.inkPrimary)
                        Row(verticalAlignment = Alignment.CenterVertically) {
                            Text("打开相机", fontSize = 12.5.sp, color = c.inkSecondary)
                            Icon(Icons.Rounded.ChevronRight, contentDescription = null, tint = c.inkMuted, modifier = Modifier.size(16.dp))
                        }
                    }
                }
            }

            // Group 3: 音源与播放
            item {
                SettingsGroupLabel("音源与播放")
                GlassCard(cornerRadius = CloudyCorners.Pane, padding = 16.dp) {
                    Row(
                        modifier = Modifier
                            .fillMaxWidth()
                            .clickable(onClick = onOpenSources)
                            .padding(vertical = 4.dp),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.SpaceBetween,
                    ) {
                        Text("声明式音源管理", fontSize = 14.sp, fontWeight = FontWeight.Medium, color = c.inkPrimary)
                        Row(verticalAlignment = Alignment.CenterVertically) {
                            Text(
                                text = if (enabledSources > 0) "$enabledSources 个已启用" else "管理音源",
                                fontSize = 12.5.sp,
                                color = c.inkSecondary,
                            )
                            Icon(Icons.Rounded.ChevronRight, contentDescription = null, tint = c.inkMuted, modifier = Modifier.size(16.dp))
                        }
                    }

                    HorizontalDivider(modifier = Modifier.padding(vertical = 11.dp), color = c.hairline)

                    Box {
                        Row(
                            modifier = Modifier
                                .fillMaxWidth()
                                .clickable { showQualityMenu = true }
                                .padding(vertical = 4.dp),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.SpaceBetween,
                        ) {
                            Text("音质偏好", fontSize = 14.sp, fontWeight = FontWeight.Medium, color = c.inkPrimary)
                            Row(verticalAlignment = Alignment.CenterVertically) {
                                Text(ui.audioQuality.label, fontSize = 12.5.sp, color = c.inkSecondary)
                                Icon(Icons.Rounded.KeyboardArrowDown, contentDescription = null, tint = c.inkMuted, modifier = Modifier.size(16.dp))
                            }
                        }
                        CloudyDropdownMenu(expanded = showQualityMenu, onDismissRequest = { showQualityMenu = false }) {
                            AudioQualityPreference.entries.forEach { pref ->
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

                    Row(
                        modifier = Modifier.fillMaxWidth(),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.SpaceBetween,
                    ) {
                        Text("播放页下滑切下一首", fontSize = 14.sp, fontWeight = FontWeight.Medium, color = c.inkPrimary)
                        CloudySwitch(
                            checked = ui.swipeDownNextTrack,
                            onCheckedChange = onToggleSwipeDownNext,
                        )
                    }
                }
            }

            // Group 4: 关于
            item {
                SettingsGroupLabel("关于")
                GlassCard(cornerRadius = CloudyCorners.Pane, padding = 16.dp) {
                    Row(verticalAlignment = Alignment.CenterVertically) {
                        CloudyBrandIcon(size = 42.dp, cornerRadius = 12.dp)
                        Spacer(Modifier.width(12.dp))
                        Column {
                            Text("Nuvra · Android", fontSize = 14.5.sp, fontWeight = FontWeight.Bold, color = c.inkPrimary)
                            Text("v1.0.0 · GNU AGPL v3 · Kotlin + Media3 + Go Core", style = MaterialTheme.typography.labelMedium, color = c.inkSecondary)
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
