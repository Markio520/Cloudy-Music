package com.markio520.cloudymusic.ui.player

import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.material3.LocalContentColor
import androidx.compose.ui.draw.drawBehind
import com.markio520.cloudymusic.ui.components.CloudyIcons
import com.markio520.cloudymusic.ui.components.CloudyGlassSheet
import com.markio520.cloudymusic.ui.components.GlassStyles
import com.markio520.cloudymusic.ui.components.lightPanelColors
import com.markio520.cloudymusic.ui.theme.LocalCloudyColors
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
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.BasicTextField
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.rounded.PlaylistAdd
import androidx.compose.material.icons.automirrored.rounded.TrendingFlat
import androidx.compose.material.icons.rounded.ArrowDownward
import androidx.compose.material.icons.rounded.ArrowUpward
import androidx.compose.material.icons.rounded.Check
import androidx.compose.material.icons.rounded.CheckBox
import androidx.compose.material.icons.rounded.CheckBoxOutlineBlank
import androidx.compose.material.icons.rounded.Close
import androidx.compose.material.icons.rounded.ContentCopy
import androidx.compose.material.icons.rounded.DeleteOutline
import androidx.compose.material.icons.rounded.Download
import androidx.compose.material.icons.rounded.DownloadDone
import androidx.compose.material.icons.rounded.GraphicEq
import androidx.compose.material.icons.rounded.IosShare
import androidx.compose.material.icons.rounded.MusicNote
import androidx.compose.material.icons.rounded.Timer
import androidx.compose.material.icons.rounded.ChevronRight
import androidx.compose.material.icons.automirrored.rounded.VolumeDown
import androidx.compose.material.icons.rounded.MyLocation
import androidx.compose.material.icons.rounded.Refresh
import androidx.compose.material.icons.rounded.Repeat
import androidx.compose.material.icons.rounded.RepeatOne
import androidx.compose.material.icons.rounded.Search
import androidx.compose.material.icons.rounded.Shuffle
import androidx.compose.material.icons.rounded.SwapVert
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.ModalBottomSheet
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Slider
import androidx.compose.material3.SliderDefaults
import androidx.compose.material3.Switch
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.rememberModalBottomSheetState
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.SolidColor
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.platform.LocalClipboardManager
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.AnnotatedString
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.markio520.cloudymusic.model.AudioQualityPreference
import com.markio520.cloudymusic.model.KaraokeStyle
import com.markio520.cloudymusic.model.LyricDisplayMode
import com.markio520.cloudymusic.model.PlayerStageStyle
import com.markio520.cloudymusic.model.LyricsUserPrefs
import com.markio520.cloudymusic.model.PlayMode
import com.markio520.cloudymusic.model.TrackItem
import com.markio520.cloudymusic.model.formatLyricsForCopy
import com.markio520.cloudymusic.playback.AudioEffectPreset
import com.markio520.cloudymusic.playback.AudioEffectState
import com.markio520.cloudymusic.playback.PlaybackController
import com.markio520.cloudymusic.playback.PlaybackUiState
import com.markio520.cloudymusic.playback.SleepTimerManager
import com.markio520.cloudymusic.playback.SleepTimerMode
import com.markio520.cloudymusic.playback.SleepTimerState
import com.markio520.cloudymusic.ui.components.formatDuration
import com.markio520.cloudymusic.ui.components.CloudySwitch
import com.markio520.cloudymusic.overlay.FloatingLyricsConfig
import com.markio520.cloudymusic.ui.theme.CloudyCorners
import com.markio520.cloudymusic.ui.theme.CloudyTheme
import kotlinx.coroutines.launch
import kotlin.math.abs
import kotlin.math.roundToInt

enum class PlayerMoreSubPanel {
    MENU,
    PLAY_MODE,
    SLEEP_TIMER,
    SPEED,
    LYRICS,
    EQUALIZER,
    STAGE_STYLE,
    QUALITY,
}

fun playModeIcon(mode: PlayMode): ImageVector = when (mode) {
    PlayMode.SEQUENTIAL -> Icons.AutoMirrored.Rounded.TrendingFlat
    PlayMode.REPEAT_ALL -> com.markio520.cloudymusic.ui.components.CloudyIcons.Repeat
    PlayMode.REPEAT_ONE -> Icons.Rounded.RepeatOne
    PlayMode.SHUFFLE -> com.markio520.cloudymusic.ui.components.CloudyIcons.Shuffle
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun PlayerMoreBottomSheet(
    track: TrackItem,
    playback: PlaybackUiState,
    sleepTimer: SleepTimerState,
    audioEffects: AudioEffectState,
    lyricsPrefs: LyricsUserPrefs,
    isDownloaded: Boolean,
    initialPanel: PlayerMoreSubPanel = PlayerMoreSubPanel.MENU,
    onDismiss: () -> Unit,
    onSelectPlayMode: (PlayMode) -> Unit,
    onStartSleepMinutes: (Int, Boolean) -> Unit,
    onStartSleepAfterCurrent: (Boolean) -> Unit,
    onStartSleepAfterTracks: (Int, Boolean) -> Unit,
    onToggleSleepFade: (Boolean) -> Unit,
    onCancelSleepTimer: () -> Unit,
    onSetSpeed: (Float, Boolean) -> Unit,
    onResetSpeed: () -> Unit,
    onBindLocalLyrics: () -> Unit,
    onUnbindLocalLyrics: () -> Unit,
    onAdjustLyricOffset: (Long) -> Unit,
    onResetLyricOffset: () -> Unit,
    onSetLyricFontScale: (Float) -> Unit,
    onSetLyricDisplayMode: (LyricDisplayMode) -> Unit,
    onRefetchLyrics: () -> Unit,
    onCopyLyricsFeedback: (String) -> Unit,
    onToggleEqEnabled: (Boolean) -> Unit,
    onSelectEqPreset: (AudioEffectPreset) -> Unit,
    onSetEqBand: (Int, Int) -> Unit,
    onSetBassBoost: (Int) -> Unit,
    onSetChannelBalance: (Float) -> Unit,
    onResetEq: () -> Unit,
    onDownloadTrack: () -> Unit,
    onAddToPlaylist: () -> Unit,
    sceneName: String = "",
    onOpenScenePicker: (() -> Unit)? = null,
    stageStyle: PlayerStageStyle = PlayerStageStyle.SCENE,
    onSelectStageStyle: (PlayerStageStyle) -> Unit = {},
    audioQuality: AudioQualityPreference = AudioQualityPreference.LOSSLESS_FIRST,
    onSelectAudioQuality: (AudioQualityPreference) -> Unit = {},
    onShareTrack: () -> Unit = {},
    onSetKaraokeStyle: (KaraokeStyle) -> Unit = {},
    floatingLyrics: FloatingLyricsConfig = FloatingLyricsConfig(),
    hasOverlayPermission: Boolean = false,
    onUpdateFloatingLyrics: (FloatingLyricsConfig) -> Unit = {},
    onRequestOverlayPermission: () -> Unit = {},
) {
    // 08c: a light, near-opaque floating glass panel over the dark player, whatever the app theme.
    val c = lightPanelColors()
    var panel by remember(initialPanel) { mutableStateOf(initialPanel) }
    val clipboard = LocalClipboardManager.current

    CloudyGlassSheet(
        onDismiss = onDismiss,
        scrim = Color.Black.copy(alpha = 0.45f),
        panel = GlassStyles.playerPanel(0.94f),
    ) {
      CompositionLocalProvider(LocalCloudyColors provides c, LocalContentColor provides c.inkPrimary) {
        val menu = panel == PlayerMoreSubPanel.MENU
        Column(
            modifier = Modifier
                .fillMaxWidth()
                .verticalScroll(rememberScrollState())
                .padding(horizontal = if (menu) 0.dp else 20.dp, vertical = if (menu) 0.dp else 6.dp),
            verticalArrangement = Arrangement.spacedBy(if (menu) 0.dp else 12.dp),
        ) {
            when (panel) {
                PlayerMoreSubPanel.MENU -> {
                    // 08c: track card · 5 quick actions · volume · 播放器样式 / 换场景 / 音质 / 倍速 / 歌词.
                    Row(Modifier.padding(start = 20.dp, end = 20.dp, top = 14.dp, bottom = 4.dp), verticalAlignment = Alignment.CenterVertically) {
                        Box(
                            modifier = Modifier
                                .size(44.dp)
                                .clip(RoundedCornerShape(8.dp))
                                .background(c.hoverVeil),
                            contentAlignment = Alignment.Center,
                        ) {
                            if (track.coverUri.isNotBlank()) {
                                coil.compose.AsyncImage(
                                    model = track.coverUri,
                                    contentDescription = null,
                                    contentScale = androidx.compose.ui.layout.ContentScale.Crop,
                                    modifier = Modifier.fillMaxSize(),
                                )
                            } else {
                                Icon(Icons.Rounded.MusicNote, null, tint = c.inkMuted, modifier = Modifier.size(20.dp))
                            }
                        }
                        Spacer(Modifier.width(12.dp))
                        Column(Modifier.weight(1f)) {
                            Text(
                                text = track.title,
                                fontSize = 15.sp,
                                fontWeight = FontWeight.SemiBold,
                                color = c.inkPrimary,
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis,
                            )
                            Text(
                                text = listOf(track.artist, track.album).filter { it.isNotBlank() }.joinToString(" · "),
                                fontSize = 12.5.sp,
                                color = c.inkSecondary,
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis,
                            )
                        }
                    }
                    Row(
                        Modifier.fillMaxWidth().padding(start = 16.dp, end = 16.dp, top = 14.dp, bottom = 6.dp),
                        horizontalArrangement = Arrangement.SpaceBetween,
                    ) {
                        QuickTile(
                            icon = if (isDownloaded) Icons.Rounded.DownloadDone else CloudyIcons.Download,
                            label = if (isDownloaded) "已下载" else "下载",
                            onClick = {
                                onDownloadTrack()
                                onDismiss()
                            },
                        )
                        QuickTile(CloudyIcons.PlaylistAdd, "加到歌单") {
                            onDismiss()
                            onAddToPlaylist()
                        }
                        QuickTile(CloudyIcons.Wave, "音效") { panel = PlayerMoreSubPanel.EQUALIZER }
                        QuickTile(CloudyIcons.Timer, if (sleepTimer.active) sleepTimer.summaryText else "定时关闭") {
                            panel = PlayerMoreSubPanel.SLEEP_TIMER
                        }
                        QuickTile(CloudyIcons.Share, "分享…") {
                            onDismiss()
                            onShareTrack()
                        }
                    }
                    SystemVolumeRow()
                    Column(Modifier.padding(start = 4.dp, end = 4.dp, top = 4.dp)) {
                        MenuValueRow("播放器样式", stageStyle.label) { panel = PlayerMoreSubPanel.STAGE_STYLE }
                        if (onOpenScenePicker != null) {
                            MenuValueRow("换场景…", sceneName, divider = true) {
                                onDismiss()
                                onOpenScenePicker()
                            }
                        }
                        MenuValueRow("音质", audioQuality.label, divider = true) { panel = PlayerMoreSubPanel.QUALITY }
                        MenuValueRow("倍速", "${"%.2f".format(playback.playbackSpeed).trimEnd('0').trimEnd('.')}×", divider = true) {
                            panel = PlayerMoreSubPanel.SPEED
                        }
                        MenuValueRow(
                            divider = true,
                            title = "歌词",
                            value = if (lyricsPrefs.karaokeStyle == KaraokeStyle.OFF) lyricsPrefs.displayMode.label
                            else "逐字动效 · ${lyricsPrefs.karaokeStyle.label}",
                        ) { panel = PlayerMoreSubPanel.LYRICS }
                    }
                }

                PlayerMoreSubPanel.STAGE_STYLE -> {
                    SubPanelHeader("播放器样式", onBack = { panel = PlayerMoreSubPanel.MENU })
                    PlayerStageStyle.entries.forEach { style ->
                        ChoiceRow(
                            title = style.label,
                            subtitle = when (style) {
                                PlayerStageStyle.SCENE -> "场景图铺满，左上大字歌词"
                                PlayerStageStyle.VINYL -> "旋转黑胶唱片"
                                PlayerStageStyle.LYRICS -> "流光背景上的滚动歌词"
                            },
                            selected = stageStyle == style,
                        ) {
                            onSelectStageStyle(style)
                            panel = PlayerMoreSubPanel.MENU
                        }
                    }
                }

                PlayerMoreSubPanel.QUALITY -> {
                    SubPanelHeader("在线音质偏好", onBack = { panel = PlayerMoreSubPanel.MENU })
                    Text("实际音质取决于所选音源支持；本地歌曲按文件原样播放", fontSize = 12.5.sp, color = c.inkSecondary)
                    listOf(AudioQualityPreference.LOSSLESS_FIRST, AudioQualityPreference.HIGH_QUALITY).forEach { pref ->
                        ChoiceRow(title = pref.label, subtitle = "", selected = audioQuality == pref) {
                            onSelectAudioQuality(pref)
                            panel = PlayerMoreSubPanel.MENU
                        }
                    }
                }

                PlayerMoreSubPanel.PLAY_MODE -> {
                    SubPanelHeader("选择播放模式", onBack = { panel = PlayerMoreSubPanel.MENU })
                    PlayMode.entries.forEach { mode ->
                        val selected = playback.playMode == mode
                        Row(
                            modifier = Modifier
                                .fillMaxWidth()
                                .clip(RoundedCornerShape(CloudyCorners.Small))
                                .background(if (selected) c.accent.copy(alpha = 0.12f) else Color.Transparent)
                                .clickable {
                                    onSelectPlayMode(mode)
                                    onDismiss()
                                }
                                .padding(horizontal = 12.dp, vertical = 12.dp),
                            verticalAlignment = Alignment.CenterVertically,
                        ) {
                            Icon(
                                imageVector = playModeIcon(mode),
                                contentDescription = mode.label,
                                tint = if (selected) c.accent else c.inkPrimary,
                                modifier = Modifier.size(20.dp),
                            )
                            Spacer(Modifier.width(12.dp))
                            Column(Modifier.weight(1f)) {
                                Text(mode.label, fontSize = 14.sp, fontWeight = FontWeight.SemiBold, color = c.inkPrimary)
                                Text(mode.description, fontSize = 12.sp, color = c.inkMuted)
                            }
                            if (selected) {
                                Icon(CloudyIcons.Check, contentDescription = "已选", tint = c.accent, modifier = Modifier.size(18.dp))
                            }
                        }
                    }
                }

                PlayerMoreSubPanel.SLEEP_TIMER -> {
                    SleepTimerPanelContent(
                        state = sleepTimer,
                        onBack = { panel = PlayerMoreSubPanel.MENU },
                        onStartMinutes = onStartSleepMinutes,
                        onStartAfterCurrent = onStartSleepAfterCurrent,
                        onStartAfterTracks = onStartSleepAfterTracks,
                        onToggleFade = onToggleSleepFade,
                        onCancel = onCancelSleepTimer,
                    )
                }

                PlayerMoreSubPanel.SPEED -> {
                    SpeedPanelContent(
                        speed = playback.playbackSpeed,
                        preservePitch = playback.preservePitch,
                        onBack = { panel = PlayerMoreSubPanel.MENU },
                        onSetSpeed = onSetSpeed,
                        onReset = onResetSpeed,
                    )
                }

                PlayerMoreSubPanel.LYRICS -> {
                    LyricsManagePanelContent(
                        track = track,
                        playback = playback,
                        prefs = lyricsPrefs,
                        onBack = { panel = PlayerMoreSubPanel.MENU },
                        onBindLocal = {
                            onDismiss()
                            onBindLocalLyrics()
                        },
                        onUnbindLocal = onUnbindLocalLyrics,
                        onAdjustOffset = onAdjustLyricOffset,
                        onResetOffset = onResetLyricOffset,
                        onSetFontScale = onSetLyricFontScale,
                        onSetDisplayMode = onSetLyricDisplayMode,
                        onSetKaraokeStyle = onSetKaraokeStyle,
                        onRefetch = onRefetchLyrics,
                        onCopy = {
                            val text = formatLyricsForCopy(playback.lyrics, lyricsPrefs.displayMode)
                            if (text.isBlank()) {
                                onCopyLyricsFeedback("当前歌曲没有可复制的歌词")
                            } else {
                                clipboard.setText(AnnotatedString(text))
                                onCopyLyricsFeedback("已复制歌词到剪贴板")
                            }
                        },
                    )
                    FloatingLyricsSection(
                        config = floatingLyrics,
                        hasOverlayPermission = hasOverlayPermission,
                        onUpdate = onUpdateFloatingLyrics,
                        onRequestPermission = onRequestOverlayPermission,
                    )
                }

                PlayerMoreSubPanel.EQUALIZER -> {
                    EqualizerPanelContent(
                        state = audioEffects,
                        onBack = { panel = PlayerMoreSubPanel.MENU },
                        onToggleEnabled = onToggleEqEnabled,
                        onSelectPreset = onSelectEqPreset,
                        onSetBand = onSetEqBand,
                        onSetBassBoost = onSetBassBoost,
                        onSetBalance = onSetChannelBalance,
                        onReset = onResetEq,
                    )
                }
            }
            Spacer(Modifier.height(if (menu) 18.dp else 10.dp))
        }
      }
    }
}

@Composable
private fun QuickTile(icon: ImageVector, label: String, onClick: () -> Unit) {
    val c = CloudyTheme.colors
    Column(
        modifier = Modifier
            .width(64.dp)
            .clip(RoundedCornerShape(12.dp))
            .clickable(onClick = onClick),
        horizontalAlignment = Alignment.CenterHorizontally,
    ) {
        Box(
            modifier = Modifier
                .size(52.dp)
                .clip(RoundedCornerShape(16.dp))
                .background(if (c.isDark) Color.White.copy(alpha = 0.08f) else Color.Black.copy(alpha = 0.05f)),
            contentAlignment = Alignment.Center,
        ) {
            Icon(icon, contentDescription = null, tint = c.inkPrimary, modifier = Modifier.size(20.dp))
        }
        Spacer(Modifier.height(6.dp))
        Text(label, fontSize = 11.5.sp, color = c.inkSecondary, maxLines = 1, overflow = TextOverflow.Ellipsis)
    }
}

/** `.srow` (48 high, 16 side padding): title 15 · value 14 muted · 16dp chevron; 0.5dp hairline above when [divider]. */
@Composable
private fun MenuValueRow(title: String, value: String, divider: Boolean = false, onClick: () -> Unit) {
    val c = CloudyTheme.colors
    Row(
        modifier = Modifier
            .fillMaxWidth()
            .heightIn(min = 48.dp)
            .then(
                if (divider) Modifier.drawBehind {
                    drawRect(c.hairline, topLeft = androidx.compose.ui.geometry.Offset(16.dp.toPx(), 0f), size = androidx.compose.ui.geometry.Size(size.width - 16.dp.toPx(), 0.5.dp.toPx()))
                } else Modifier,
            )
            .clickable(onClick = onClick)
            .padding(horizontal = 16.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Text(title, fontSize = 15.sp, color = c.inkPrimary, modifier = Modifier.weight(1f), maxLines = 1)
        if (value.isNotBlank()) {
            Text(value, fontSize = 14.sp, color = c.inkSecondary, maxLines = 1, overflow = TextOverflow.Ellipsis)
        }
        Spacer(Modifier.width(2.dp))
        Icon(CloudyIcons.ChevronRight, contentDescription = null, tint = c.inkMuted, modifier = Modifier.size(16.dp))
    }
}

@Composable
private fun ChoiceRow(title: String, subtitle: String, selected: Boolean, onClick: () -> Unit) {
    val c = CloudyTheme.colors
    Row(
        modifier = Modifier
            .fillMaxWidth()
            .clip(RoundedCornerShape(CloudyCorners.Small))
            .background(if (selected) c.accent.copy(alpha = 0.12f) else Color.Transparent)
            .clickable(onClick = onClick)
            .padding(horizontal = 12.dp, vertical = 12.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Column(Modifier.weight(1f)) {
            Text(title, fontSize = 15.sp, fontWeight = FontWeight.SemiBold, color = c.inkPrimary)
            if (subtitle.isNotBlank()) Text(subtitle, fontSize = 12.5.sp, color = c.inkMuted)
        }
        if (selected) {
            Icon(CloudyIcons.Check, contentDescription = "已选", tint = c.accent, modifier = Modifier.size(18.dp))
        }
    }
}

/**
 * System media volume (STREAM_MUSIC) slider. Follows hardware-key changes through a settings
 * observer while the sheet is open.
 */
@Composable
private fun SystemVolumeRow() {
    val c = CloudyTheme.colors
    val context = androidx.compose.ui.platform.LocalContext.current
    val audio = remember(context) {
        context.getSystemService(android.content.Context.AUDIO_SERVICE) as? android.media.AudioManager
    } ?: return
    val max = remember(audio) { audio.getStreamMaxVolume(android.media.AudioManager.STREAM_MUSIC).coerceAtLeast(1) }
    var level by remember { mutableStateOf(audio.getStreamVolume(android.media.AudioManager.STREAM_MUSIC)) }
    var dragging by remember { mutableStateOf(false) }
    var dragFraction by remember { mutableStateOf(0f) }
    androidx.compose.runtime.DisposableEffect(audio) {
        val observer = object : android.database.ContentObserver(android.os.Handler(android.os.Looper.getMainLooper())) {
            override fun onChange(selfChange: Boolean) {
                level = audio.getStreamVolume(android.media.AudioManager.STREAM_MUSIC)
            }
        }
        context.contentResolver.registerContentObserver(android.provider.Settings.System.CONTENT_URI, true, observer)
        onDispose { context.contentResolver.unregisterContentObserver(observer) }
    }
    fun apply(fraction: Float) {
        val target = (fraction * max).roundToInt().coerceIn(0, max)
        if (target != level) {
            runCatching { audio.setStreamVolume(android.media.AudioManager.STREAM_MUSIC, target, 0) }
            level = audio.getStreamVolume(android.media.AudioManager.STREAM_MUSIC)
        }
    }
    Row(
        modifier = Modifier
            .fillMaxWidth()
            .padding(start = 22.dp, end = 22.dp, top = 10.dp, bottom = 6.dp)
            .semantics { contentDescription = "媒体音量 $level / $max" },
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Icon(CloudyIcons.Wave, contentDescription = null, tint = c.inkSecondary, modifier = Modifier.size(18.dp))
        Spacer(Modifier.width(12.dp))
        com.markio520.cloudymusic.ui.components.CloudyScrubBar(
            value = if (dragging) dragFraction else level.toFloat() / max,
            onValueChange = { frac ->
                dragging = true
                dragFraction = frac
                apply(frac)
            },
            onValueChangeFinished = { dragging = false },
            activeColor = c.inkPrimary,
            inactiveColor = c.inkPrimary.copy(alpha = 0.08f),
            modifier = Modifier.weight(1f),
        )
    }
}

@Composable
private fun SubPanelHeader(title: String, onBack: () -> Unit) {
    val c = CloudyTheme.colors
    Row(
        modifier = Modifier.fillMaxWidth(),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.SpaceBetween,
    ) {
        Text(title, fontSize = 16.sp, fontWeight = FontWeight.Bold, color = c.inkPrimary)
        TextButton(onClick = onBack) { Text("返回", color = c.accent) }
    }
}

@Composable
private fun SleepTimerPanelContent(
    state: SleepTimerState,
    onBack: () -> Unit,
    onStartMinutes: (Int, Boolean) -> Unit,
    onStartAfterCurrent: (Boolean) -> Unit,
    onStartAfterTracks: (Int, Boolean) -> Unit,
    onToggleFade: (Boolean) -> Unit,
    onCancel: () -> Unit,
) {
    val c = CloudyTheme.colors
    var customMinutes by remember { mutableStateOf("") }
    var trackCountText by remember { mutableStateOf("3") }

    SubPanelHeader("定时关闭", onBack = onBack)
    if (state.active) {
        Row(
            modifier = Modifier
                .fillMaxWidth()
                .clip(RoundedCornerShape(CloudyCorners.Small))
                .background(c.accent.copy(alpha = 0.12f))
                .padding(horizontal = 12.dp, vertical = 10.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.SpaceBetween,
        ) {
            Text(state.summaryText, fontSize = 13.5.sp, fontWeight = FontWeight.SemiBold, color = c.accent)
            TextButton(onClick = onCancel) { Text("取消定时", color = c.accent) }
        }
    }

    Row(
        modifier = Modifier
            .fillMaxWidth()
            .horizontalScroll(rememberScrollState()),
        horizontalArrangement = Arrangement.spacedBy(8.dp),
    ) {
        SleepTimerManager.PRESET_MINUTES.forEach { mins ->
            Box(
                modifier = Modifier
                    .clip(CircleShape)
                    .background(c.hoverVeil)
                    .clickable { onStartMinutes(mins, state.fadeOutEnabled) }
                    .padding(horizontal = 14.dp, vertical = 8.dp),
            ) {
                Text("${mins} 分钟", fontSize = 13.sp, color = c.inkPrimary)
            }
        }
    }

    Row(
        modifier = Modifier.fillMaxWidth(),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(8.dp),
    ) {
        OutlinedTextField(
            value = customMinutes,
            onValueChange = { customMinutes = it.filter(Char::isDigit).take(3) },
            label = { Text("自定义分钟") },
            singleLine = true,
            keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Number),
            modifier = Modifier.weight(1f),
        )
        TextButton(
            onClick = {
                val mins = customMinutes.toIntOrNull() ?: return@TextButton
                if (mins > 0) onStartMinutes(mins, state.fadeOutEnabled)
            },
        ) { Text("确定", color = c.accent) }
    }

    Row(
        modifier = Modifier.fillMaxWidth(),
        horizontalArrangement = Arrangement.spacedBy(8.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Box(
            modifier = Modifier
                .clip(RoundedCornerShape(CloudyCorners.Small))
                .background(if (state.mode == SleepTimerMode.AFTER_CURRENT_TRACK) c.accent.copy(alpha = 0.15f) else c.hoverVeil)
                .clickable { onStartAfterCurrent(state.fadeOutEnabled) }
                .padding(horizontal = 12.dp, vertical = 10.dp),
        ) {
            Text("播完当前歌曲后停止", fontSize = 13.sp, color = c.inkPrimary)
        }
    }

    Row(
        modifier = Modifier.fillMaxWidth(),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(8.dp),
    ) {
        OutlinedTextField(
            value = trackCountText,
            onValueChange = { trackCountText = it.filter(Char::isDigit).take(2) },
            label = { Text("播完指定首数") },
            singleLine = true,
            keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Number),
            modifier = Modifier.weight(1f),
        )
        TextButton(
            onClick = {
                val cnt = trackCountText.toIntOrNull() ?: return@TextButton
                if (cnt > 0) onStartAfterTracks(cnt, state.fadeOutEnabled)
            },
        ) { Text("设首数", color = c.accent) }
    }

    Row(
        modifier = Modifier.fillMaxWidth(),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.SpaceBetween,
    ) {
        Column(Modifier.weight(1f)) {
            Text("到时渐弱音量", fontSize = 14.sp, color = c.inkPrimary)
            Text("停止前最后 10 秒平滑淡出，结束后自动恢复音量", fontSize = 12.sp, color = c.inkMuted)
        }
        Switch(checked = state.fadeOutEnabled, onCheckedChange = onToggleFade)
    }
}

@Composable
private fun SpeedPanelContent(
    speed: Float,
    preservePitch: Boolean,
    onBack: () -> Unit,
    onSetSpeed: (Float, Boolean) -> Unit,
    onReset: () -> Unit,
) {
    val c = CloudyTheme.colors
    SubPanelHeader("播放速度", onBack = onBack)

    Row(
        modifier = Modifier.fillMaxWidth(),
        horizontalArrangement = Arrangement.SpaceBetween,
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Text(
            text = "${"%.2f".format(speed)}×",
            fontSize = 22.sp,
            fontWeight = FontWeight.Bold,
            color = c.accent,
        )
        TextButton(onClick = onReset) { Text("恢复正常速度 (1.0×)", color = c.accent) }
    }

    Slider(
        value = speed,
        onValueChange = { raw ->
            val snapped = (raw * 20f).roundToInt() / 20f
            onSetSpeed(snapped.coerceIn(0.5f, 2.0f), preservePitch)
        },
        valueRange = 0.5f..2.0f,
        colors = SliderDefaults.colors(thumbColor = c.accent, activeTrackColor = c.accent),
    )

    Row(
        modifier = Modifier
            .fillMaxWidth()
            .horizontalScroll(rememberScrollState()),
        horizontalArrangement = Arrangement.spacedBy(8.dp),
    ) {
        PlaybackController.SPEED_PRESETS.forEach { preset ->
            val selected = kotlin.math.abs(speed - preset) < 0.02f
            Box(
                modifier = Modifier
                    .clip(CircleShape)
                    .background(if (selected) c.accent else c.hoverVeil)
                    .clickable { onSetSpeed(preset, preservePitch) }
                    .padding(horizontal = 12.dp, vertical = 7.dp),
            ) {
                Text(
                    text = "${preset}×",
                    fontSize = 12.5.sp,
                    color = if (selected) Color.White else c.inkPrimary,
                    fontWeight = if (selected) FontWeight.Bold else FontWeight.Normal,
                )
            }
        }
    }

    Row(
        modifier = Modifier.fillMaxWidth(),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.SpaceBetween,
    ) {
        Column(Modifier.weight(1f)) {
            Text("保持音调不变", fontSize = 14.sp, color = c.inkPrimary)
            Text("变速时不改变人声与乐器音高", fontSize = 12.sp, color = c.inkMuted)
        }
        Switch(checked = preservePitch, onCheckedChange = { onSetSpeed(speed, it) })
    }
}

@Composable
private fun LyricsManagePanelContent(
    track: TrackItem,
    playback: PlaybackUiState,
    prefs: LyricsUserPrefs,
    onBack: () -> Unit,
    onBindLocal: () -> Unit,
    onUnbindLocal: () -> Unit,
    onAdjustOffset: (Long) -> Unit,
    onResetOffset: () -> Unit,
    onSetFontScale: (Float) -> Unit,
    onSetDisplayMode: (LyricDisplayMode) -> Unit,
    onSetKaraokeStyle: (KaraokeStyle) -> Unit,
    onRefetch: () -> Unit,
    onCopy: () -> Unit,
) {
    val c = CloudyTheme.colors
    val offsetMs = prefs.offsetFor(track.identityKey)
    val hasBound = prefs.boundLocalLyricsUri.containsKey(track.identityKey)

    SubPanelHeader("歌词管理", onBack = onBack)

    // Display mode: 原文 / 翻译 / 音译 / 双语
    Text("显示内容", fontSize = 13.sp, color = c.inkSecondary)
    Row(
        modifier = Modifier
            .fillMaxWidth()
            .horizontalScroll(rememberScrollState()),
        horizontalArrangement = Arrangement.spacedBy(8.dp),
    ) {
        LyricDisplayMode.entries.forEach { mode ->
            val active = prefs.displayMode == mode
            Box(
                modifier = Modifier
                    .clip(CircleShape)
                    .background(if (active) c.accent else c.hoverVeil)
                    .clickable { onSetDisplayMode(mode) }
                    .padding(horizontal = 12.dp, vertical = 7.dp),
            ) {
                Text(mode.label, fontSize = 12.5.sp, color = if (active) Color.White else c.inkPrimary)
            }
        }
    }

    // 逐字动效: 关闭 / 小 / 中 / 大
    Text("逐字动效", fontSize = 13.sp, color = c.inkSecondary)
    Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
        KaraokeStyle.entries.forEach { style ->
            val active = prefs.karaokeStyle == style
            Box(
                modifier = Modifier
                    .clip(CircleShape)
                    .background(if (active) c.accent else c.hoverVeil)
                    .clickable { onSetKaraokeStyle(style) }
                    .padding(horizontal = 14.dp, vertical = 7.dp),
            ) {
                Text(style.label, fontSize = 12.5.sp, color = if (active) Color.White else c.inkPrimary)
            }
        }
    }

    // Offset
    Row(
        modifier = Modifier.fillMaxWidth(),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.SpaceBetween,
    ) {
        Text(
            text = "时间偏移：${if (offsetMs >= 0) "+" else ""}${"%.1f".format(offsetMs / 1000.0)} 秒",
            fontSize = 13.5.sp,
            color = c.inkPrimary,
        )
        Row(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
            TextButton(onClick = { onAdjustOffset(-500L) }) { Text("提前0.5s", color = c.accent) }
            TextButton(onClick = { onResetOffset() }) { Text("重置", color = c.inkSecondary) }
            TextButton(onClick = { onAdjustOffset(500L) }) { Text("延后0.5s", color = c.accent) }
        }
    }

    // Font scale
    Row(
        modifier = Modifier.fillMaxWidth(),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.SpaceBetween,
    ) {
        Text("歌词字号 (${(prefs.fontScale * 100).roundToInt()}%)", fontSize = 13.5.sp, color = c.inkPrimary)
    }
    Slider(
        value = prefs.fontScale,
        onValueChange = { onSetFontScale(it.coerceIn(0.8f, 1.5f)) },
        valueRange = 0.8f..1.5f,
        colors = SliderDefaults.colors(thumbColor = c.accent, activeTrackColor = c.accent),
    )

    Row(
        modifier = Modifier.fillMaxWidth(),
        horizontalArrangement = Arrangement.spacedBy(8.dp),
    ) {
        TextButton(onClick = onBindLocal) { Text("选择本地歌词", color = c.accent) }
        if (hasBound) {
            TextButton(onClick = onUnbindLocal) { Text("解除绑定", color = c.inkSecondary) }
        }
        TextButton(onClick = onRefetch) { Text("重新匹配", color = c.accent) }
        TextButton(onClick = onCopy) {
            Icon(Icons.Rounded.ContentCopy, contentDescription = null, modifier = Modifier.size(16.dp), tint = c.inkPrimary)
            Spacer(Modifier.width(4.dp))
            Text("复制", color = c.inkPrimary)
        }
    }
}

/** 桌面悬浮歌词 (moved here from 设置): one switch, then compact chip rows once it is on. */
@Composable
private fun FloatingLyricsSection(
    config: FloatingLyricsConfig,
    hasOverlayPermission: Boolean,
    onUpdate: (FloatingLyricsConfig) -> Unit,
    onRequestPermission: () -> Unit,
) {
    val c = CloudyTheme.colors
    Row(
        modifier = Modifier
            .fillMaxWidth()
            .padding(top = 4.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Column(Modifier.weight(1f)) {
            Text("桌面悬浮歌词", fontSize = 14.sp, color = c.inkPrimary)
            if (!hasOverlayPermission) {
                Text("开启时才会申请悬浮窗权限", fontSize = 12.sp, color = c.inkMuted)
            }
        }
        CloudySwitch(
            checked = config.enabled,
            onCheckedChange = { want ->
                if (want && !hasOverlayPermission) onRequestPermission() else onUpdate(config.copy(enabled = want))
            },
        )
    }
    if (!config.enabled) return
    LyricChipRow(
        "显示",
        listOf("双行" to config.twoLines, "优先翻译" to config.showTranslation, "暂停时隐藏" to config.hideWhenPaused, "锁定位置" to config.locked),
    ) { label ->
        onUpdate(
            when (label) {
                "双行" -> config.copy(twoLines = !config.twoLines)
                "优先翻译" -> config.copy(showTranslation = !config.showTranslation)
                "暂停时隐藏" -> config.copy(hideWhenPaused = !config.hideWhenPaused)
                else -> config.copy(locked = !config.locked)
            },
        )
    }
    val sizes = listOf(14f to "小", 16f to "标准", 19f to "大", 22f to "特大")
    val size = sizes.minBy { abs(it.first - config.fontSizeSp) }.first
    LyricChipRow("字号", sizes.map { it.second to (it.first == size) }) { label ->
        onUpdate(config.copy(fontSizeSp = sizes.first { it.second == label }.first))
    }
    val alphas = listOf(0.55f to "55%", 0.75f to "75%", 0.88f to "88%", 1.0f to "100%")
    val alpha = alphas.minBy { abs(it.first - config.alpha) }.first
    LyricChipRow("不透明度", alphas.map { it.second to (it.first == alpha) }) { label ->
        onUpdate(config.copy(alpha = alphas.first { it.second == label }.first))
    }
    val colors = listOf("#FFFFFF" to "白色", "#89EBCB" to "薄荷", "#FFDB88" to "暖黄", "#FFABCC" to "粉色")
    LyricChipRow("颜色", colors.map { it.second to (it.first == config.textColorHex) }) { label ->
        onUpdate(config.copy(textColorHex = colors.first { it.second == label }.first))
    }
}

@Composable
private fun LyricChipRow(title: String, chips: List<Pair<String, Boolean>>, onClick: (String) -> Unit) {
    val c = CloudyTheme.colors
    Row(verticalAlignment = Alignment.CenterVertically) {
        Text(title, fontSize = 12.5.sp, color = c.inkSecondary, modifier = Modifier.width(56.dp))
        Row(
            modifier = Modifier.horizontalScroll(rememberScrollState()),
            horizontalArrangement = Arrangement.spacedBy(6.dp),
        ) {
            chips.forEach { (label, active) ->
                Box(
                    modifier = Modifier
                        .clip(CircleShape)
                        .background(if (active) c.accent else c.hoverVeil)
                        .clickable { onClick(label) }
                        .padding(horizontal = 11.dp, vertical = 6.dp),
                ) {
                    Text(label, fontSize = 12.sp, color = if (active) Color.White else c.inkPrimary)
                }
            }
        }
    }
}

@Composable
private fun EqualizerPanelContent(
    state: AudioEffectState,
    onBack: () -> Unit,
    onToggleEnabled: (Boolean) -> Unit,
    onSelectPreset: (AudioEffectPreset) -> Unit,
    onSetBand: (Int, Int) -> Unit,
    onSetBassBoost: (Int) -> Unit,
    onSetBalance: (Float) -> Unit,
    onReset: () -> Unit,
) {
    val c = CloudyTheme.colors
    SubPanelHeader("音效与均衡器", onBack = onBack)

    if (!state.supported && !state.balanceSupported) {
        Text(
            text = state.unsupportedReason.orEmpty().ifBlank { "当前设备不支持原生均衡器音效" },
            fontSize = 13.sp,
            color = c.inkMuted,
        )
        return
    }

    Row(
        modifier = Modifier.fillMaxWidth(),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.SpaceBetween,
    ) {
        Text("启用音效", fontSize = 14.sp, fontWeight = FontWeight.SemiBold, color = c.inkPrimary)
        Row(verticalAlignment = Alignment.CenterVertically) {
            TextButton(onClick = onReset) { Text("恢复默认", color = c.accent) }
            Switch(checked = state.enabled, onCheckedChange = onToggleEnabled)
        }
    }

    if (state.supported) {
        Row(
            modifier = Modifier
                .fillMaxWidth()
                .horizontalScroll(rememberScrollState()),
            horizontalArrangement = Arrangement.spacedBy(8.dp),
        ) {
            AudioEffectPreset.entries.filter { it != AudioEffectPreset.CUSTOM }.forEach { preset ->
                val active = state.preset == preset
                Box(
                    modifier = Modifier
                        .clip(CircleShape)
                        .background(if (active) c.accent else c.hoverVeil)
                        .clickable(enabled = state.enabled) { onSelectPreset(preset) }
                        .padding(horizontal = 12.dp, vertical = 6.dp),
                ) {
                    Text(preset.label, fontSize = 12.sp, color = if (active) Color.White else c.inkPrimary)
                }
            }
        }

        Column(verticalArrangement = Arrangement.spacedBy(4.dp)) {
            state.bands.forEach { band ->
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    Text(band.freqLabel, fontSize = 11.5.sp, color = c.inkSecondary, modifier = Modifier.width(56.dp))
                    Slider(
                        value = band.levelMb.toFloat(),
                        onValueChange = { onSetBand(band.index, it.roundToInt()) },
                        valueRange = band.minLevelMb.toFloat()..band.maxLevelMb.toFloat(),
                        enabled = state.enabled,
                        modifier = Modifier.weight(1f),
                        colors = SliderDefaults.colors(thumbColor = c.accent, activeTrackColor = c.accent),
                    )
                    Text(
                        text = "${band.levelMb / 100}dB",
                        fontSize = 11.sp,
                        color = c.inkMuted,
                        modifier = Modifier.width(42.dp),
                    )
                }
            }
        }
    } else if (!state.unsupportedReason.isNullOrBlank()) {
        Text(state.unsupportedReason.orEmpty(), fontSize = 12.sp, color = c.inkMuted)
    }

    if (state.bassBoostSupported) {
        Row(
            modifier = Modifier.fillMaxWidth(),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Text("低音增强", fontSize = 13.sp, color = c.inkPrimary, modifier = Modifier.width(68.dp))
            Slider(
                value = state.bassBoostStrength.toFloat(),
                onValueChange = { onSetBassBoost(it.roundToInt()) },
                valueRange = 0f..1000f,
                enabled = state.enabled,
                modifier = Modifier.weight(1f),
                colors = SliderDefaults.colors(thumbColor = c.accent, activeTrackColor = c.accent),
            )
            Text("${state.bassBoostStrength / 10}%", fontSize = 11.5.sp, color = c.inkMuted, modifier = Modifier.width(40.dp))
        }
    }

    if (state.balanceSupported) {
        Row(
            modifier = Modifier.fillMaxWidth(),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Text("声道平衡", fontSize = 13.sp, color = c.inkPrimary, modifier = Modifier.width(68.dp))
            Slider(
                value = state.channelBalance,
                onValueChange = onSetBalance,
                valueRange = -1f..1f,
                enabled = state.enabled,
                modifier = Modifier.weight(1f),
                colors = SliderDefaults.colors(thumbColor = c.accent, activeTrackColor = c.accent),
            )
            val label = when {
                state.channelBalance < -0.05f -> "左"
                state.channelBalance > 0.05f -> "右"
                else -> "中"
            }
            Text(label, fontSize = 11.5.sp, color = c.inkMuted, modifier = Modifier.width(30.dp))
        }
    }
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun EnhancedQueueSheet(
    playback: PlaybackUiState,
    onDismiss: () -> Unit,
    onSelectIndex: (Int) -> Unit,
    onRemoveIndex: (Int) -> Unit,
    onMoveItem: (Int, Int) -> Unit,
    onRemoveBatch: (Set<String>) -> Unit,
    onClearAll: () -> Unit,
    onClearOthers: () -> Unit,
    onClearPlayed: () -> Unit,
    onUndoClear: () -> Unit,
    onSaveAsPlaylist: (String) -> Unit,
) {
    val c = CloudyTheme.colors
    val listState = rememberLazyListState()
    val scope = rememberCoroutineScope()
    var query by remember { mutableStateOf("") }
    var batchMode by remember { mutableStateOf(false) }
    var reorderMode by remember { mutableStateOf(false) }
    var selectedKeys by remember { mutableStateOf(setOf<String>()) }
    var confirmClearAction by remember { mutableStateOf<String?>(null) } // "all" | "others" | "played"
    var showSaveDialog by remember { mutableStateOf(false) }
    var saveName by remember { mutableStateOf("当前队列") }

    val indexedQueue = remember(playback.queue, query) {
        val q = query.trim()
        playback.queue.mapIndexedNotNull { idx, item ->
            if (q.isEmpty() || item.title.contains(q, true) || item.artist.contains(q, true)) {
                idx to item
            } else null
        }
    }

    ModalBottomSheet(
        onDismissRequest = onDismiss,
        sheetState = rememberModalBottomSheetState(skipPartiallyExpanded = true),
        containerColor = c.surface,
        shape = RoundedCornerShape(topStart = CloudyCorners.Dialog, topEnd = CloudyCorners.Dialog),
    ) {
        Column(
            modifier = Modifier
                .fillMaxWidth()
                .heightIn(max = 580.dp)
                .navigationBarsPadding()
                .padding(horizontal = 18.dp),
        ) {
            // Header: title + count + total duration + actions
            Row(
                modifier = Modifier.fillMaxWidth(),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.SpaceBetween,
            ) {
                Column(Modifier.weight(1f)) {
                    Text(
                        text = "播放队列 (${playback.queue.size})",
                        fontSize = 16.sp,
                        fontWeight = FontWeight.Bold,
                        color = c.inkPrimary,
                    )
                    Text(
                        text = "总时长 ${formatDuration(playback.queueTotalDurationMs)} · ${playback.playMode.label}",
                        fontSize = 12.sp,
                        color = c.inkMuted,
                    )
                }
                Row(verticalAlignment = Alignment.CenterVertically) {
                    if (playback.currentIndex in playback.queue.indices && query.isBlank()) {
                        IconButton(onClick = {
                            scope.launch { listState.animateScrollToItem(playback.currentIndex) }
                        }) {
                            Icon(Icons.Rounded.MyLocation, contentDescription = "定位当前播放", tint = c.accent, modifier = Modifier.size(20.dp))
                        }
                    }
                    IconButton(onClick = {
                        reorderMode = !reorderMode
                        if (reorderMode) {
                            batchMode = false
                            query = ""
                        }
                    }) {
                        Icon(
                            Icons.Rounded.SwapVert,
                            contentDescription = "调整队列顺序",
                            tint = if (reorderMode) c.accent else c.inkSecondary,
                            modifier = Modifier.size(20.dp),
                        )
                    }
                    IconButton(onClick = {
                        batchMode = !batchMode
                        if (batchMode) reorderMode = false else selectedKeys = emptySet()
                    }) {
                        Icon(
                            Icons.Rounded.CheckBox,
                            contentDescription = "批量管理队列",
                            tint = if (batchMode) c.accent else c.inkSecondary,
                            modifier = Modifier.size(20.dp),
                        )
                    }
                }
            }

            Spacer(Modifier.height(8.dp))

            // Quick action strip
            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .horizontalScroll(rememberScrollState()),
                horizontalArrangement = Arrangement.spacedBy(8.dp),
            ) {
                if (playback.canUndoQueueClear) {
                    QueueChip("撤销清空", highlight = true) { onUndoClear() }
                }
                if (playback.queue.isNotEmpty()) {
                    QueueChip("存为歌单") { showSaveDialog = true }
                    if (playback.queue.size > 1) {
                        QueueChip("清除当前以外") { confirmClearAction = "others" }
                    }
                    if (playback.currentIndex > 0) {
                        QueueChip("清除已播放") { confirmClearAction = "played" }
                    }
                    QueueChip("停止并清空队列") { confirmClearAction = "all" }
                }
            }

            Spacer(Modifier.height(8.dp))

            // Queue search box
            if (playback.queue.isNotEmpty() && !reorderMode) {
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .height(38.dp)
                        .clip(CircleShape)
                        .background(c.hoverVeil)
                        .padding(horizontal = 12.dp),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    Icon(CloudyIcons.Search, contentDescription = null, tint = c.inkMuted, modifier = Modifier.size(16.dp))
                    Spacer(Modifier.width(6.dp))
                    Box(Modifier.weight(1f), contentAlignment = Alignment.CenterStart) {
                        if (query.isEmpty()) Text("在队列中搜索曲目或歌手", fontSize = 12.5.sp, color = c.inkMuted)
                        BasicTextField(
                            value = query,
                            onValueChange = { query = it },
                            singleLine = true,
                            textStyle = MaterialTheme.typography.bodyMedium.copy(color = c.inkPrimary),
                            cursorBrush = SolidColor(c.accent),
                            modifier = Modifier.fillMaxWidth(),
                        )
                    }
                    if (query.isNotEmpty()) {
                        IconButton(onClick = { query = "" }, modifier = Modifier.size(28.dp)) {
                            Icon(CloudyIcons.Close, contentDescription = "清除", tint = c.inkMuted, modifier = Modifier.size(15.dp))
                        }
                    }
                }
                Spacer(Modifier.height(8.dp))
            }

            if (batchMode && selectedKeys.isNotEmpty()) {
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .clip(RoundedCornerShape(CloudyCorners.Small))
                        .background(c.accent.copy(alpha = 0.12f))
                        .padding(horizontal = 12.dp, vertical = 6.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.SpaceBetween,
                ) {
                    Text("已选 ${selectedKeys.size} 首", fontSize = 13.sp, color = c.accent, fontWeight = FontWeight.SemiBold)
                    TextButton(onClick = {
                        onRemoveBatch(selectedKeys)
                        selectedKeys = emptySet()
                        batchMode = false
                    }) {
                        Text("批量移除", color = c.accent)
                    }
                }
                Spacer(Modifier.height(6.dp))
            }

            if (indexedQueue.isEmpty()) {
                Box(
                    modifier = Modifier
                        .fillMaxWidth()
                        .padding(vertical = 36.dp),
                    contentAlignment = Alignment.Center,
                ) {
                    Text(
                        text = if (playback.queue.isEmpty()) "播放队列为空" else "未找到匹配曲目",
                        fontSize = 13.5.sp,
                        color = c.inkMuted,
                    )
                }
            } else {
                LazyColumn(
                    state = listState,
                    modifier = Modifier
                        .fillMaxWidth()
                        .weight(1f, fill = false),
                    contentPadding = PaddingValues(bottom = 16.dp),
                ) {
                    itemsIndexed(indexedQueue, key = { _, pair -> "${pair.first}:${pair.second.identityKey}" }) { _, (realIdx, item) ->
                        val active = realIdx == playback.currentIndex
                        val checked = item.identityKey in selectedKeys
                        Row(
                            modifier = Modifier
                                .fillMaxWidth()
                                .clip(RoundedCornerShape(CloudyCorners.Small))
                                .clickable {
                                    if (batchMode) {
                                        selectedKeys = if (checked) selectedKeys - item.identityKey else selectedKeys + item.identityKey
                                    } else if (!reorderMode) {
                                        onSelectIndex(realIdx)
                                    }
                                }
                                .padding(horizontal = 8.dp, vertical = 9.dp),
                            verticalAlignment = Alignment.CenterVertically,
                        ) {
                            if (batchMode) {
                                Icon(
                                    imageVector = if (checked) Icons.Rounded.CheckBox else Icons.Rounded.CheckBoxOutlineBlank,
                                    contentDescription = null,
                                    tint = if (checked) c.accent else c.inkMuted,
                                    modifier = Modifier.size(20.dp),
                                )
                                Spacer(Modifier.width(10.dp))
                            }
                            Column(Modifier.weight(1f)) {
                                Text(
                                    text = item.title,
                                    fontSize = 14.sp,
                                    fontWeight = if (active) FontWeight.Bold else FontWeight.Medium,
                                    color = if (active) c.accent else c.inkPrimary,
                                    maxLines = 1,
                                    overflow = TextOverflow.Ellipsis,
                                )
                                Text(
                                    text = item.artist,
                                    fontSize = 12.sp,
                                    color = c.inkMuted,
                                    maxLines = 1,
                                    overflow = TextOverflow.Ellipsis,
                                )
                            }
                            if (reorderMode) {
                                IconButton(
                                    onClick = { if (realIdx > 0) onMoveItem(realIdx, realIdx - 1) },
                                    enabled = realIdx > 0,
                                    modifier = Modifier.size(34.dp),
                                ) {
                                    Icon(Icons.Rounded.ArrowUpward, contentDescription = "上移", tint = c.inkPrimary, modifier = Modifier.size(18.dp))
                                }
                                IconButton(
                                    onClick = { if (realIdx < playback.queue.lastIndex) onMoveItem(realIdx, realIdx + 1) },
                                    enabled = realIdx < playback.queue.lastIndex,
                                    modifier = Modifier.size(34.dp),
                                ) {
                                    Icon(Icons.Rounded.ArrowDownward, contentDescription = "下移", tint = c.inkPrimary, modifier = Modifier.size(18.dp))
                                }
                            } else if (!batchMode) {
                                IconButton(onClick = { onRemoveIndex(realIdx) }, modifier = Modifier.size(34.dp)) {
                                    Icon(CloudyIcons.Close, contentDescription = "从队列移除", tint = c.inkMuted, modifier = Modifier.size(17.dp))
                                }
                            }
                        }
                    }
                }
            }
        }
    }

    confirmClearAction?.let { action ->
        val (title, msg) = when (action) {
            "all" -> "停止并清空队列" to "将停止当前播放并清空队列中的 ${playback.queue.size} 首歌曲（操作后支持撤销）。"
            "others" -> "清除当前以外的歌曲" to "仅保留当前歌曲，移除队列中的其余 ${playback.queue.size - 1} 首歌曲。"
            else -> "清除已播放歌曲" to "将移除当前歌曲之前的 ${playback.currentIndex} 首已播放曲目。"
        }
        AlertDialog(
            onDismissRequest = { confirmClearAction = null },
            title = { Text(title) },
            text = { Text(msg) },
            confirmButton = {
                TextButton(onClick = {
                    when (action) {
                        "all" -> onClearAll()
                        "others" -> onClearOthers()
                        "played" -> onClearPlayed()
                    }
                    confirmClearAction = null
                }) { Text("确认", color = c.accent) }
            },
            dismissButton = {
                TextButton(onClick = { confirmClearAction = null }) { Text("取消") }
            },
        )
    }

    if (showSaveDialog) {
        AlertDialog(
            onDismissRequest = { showSaveDialog = false },
            title = { Text("将队列保存为歌单") },
            text = {
                OutlinedTextField(
                    value = saveName,
                    onValueChange = { saveName = it },
                    label = { Text("歌单名称") },
                    singleLine = true,
                )
            },
            confirmButton = {
                TextButton(onClick = {
                    onSaveAsPlaylist(saveName)
                    showSaveDialog = false
                }) { Text("保存", color = c.accent) }
            },
            dismissButton = {
                TextButton(onClick = { showSaveDialog = false }) { Text("取消") }
            },
        )
    }
}

@Composable
private fun QueueChip(label: String, highlight: Boolean = false, onClick: () -> Unit) {
    val c = CloudyTheme.colors
    Box(
        modifier = Modifier
            .clip(CircleShape)
            .background(if (highlight) c.accent.copy(alpha = 0.14f) else c.hoverVeil)
            .clickable(onClick = onClick)
            .padding(horizontal = 11.dp, vertical = 6.dp),
    ) {
        Text(
            text = label,
            fontSize = 12.sp,
            fontWeight = if (highlight) FontWeight.SemiBold else FontWeight.Normal,
            color = if (highlight) c.accent else c.inkPrimary,
        )
    }
}
