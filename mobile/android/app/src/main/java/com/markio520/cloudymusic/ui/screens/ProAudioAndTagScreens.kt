package com.markio520.cloudymusic.ui.screens

import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.ui.platform.LocalContext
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
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.rounded.ArrowBack
import androidx.compose.material.icons.rounded.BluetoothAudio
import androidx.compose.material.icons.rounded.BookmarkAdd
import androidx.compose.material.icons.rounded.BookmarkBorder
import androidx.compose.material.icons.rounded.CheckCircle
import androidx.compose.material.icons.rounded.Close
import androidx.compose.material.icons.rounded.DeleteOutline
import androidx.compose.material.icons.rounded.FolderOpen
import androidx.compose.material.icons.rounded.Headphones
import androidx.compose.material.icons.rounded.Image
import androidx.compose.material.icons.rounded.Info
import androidx.compose.material.icons.rounded.LibraryMusic
import androidx.compose.material.icons.rounded.Lyrics
import androidx.compose.material.icons.rounded.RadioButtonUnchecked
import androidx.compose.material.icons.rounded.Refresh
import androidx.compose.material.icons.rounded.Repeat
import androidx.compose.material.icons.rounded.Restore
import androidx.compose.material.icons.rounded.Save
import androidx.compose.material.icons.rounded.Shield
import androidx.compose.material.icons.rounded.Speaker
import androidx.compose.material.icons.rounded.Tune
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.ModalBottomSheet
import androidx.compose.material3.Slider
import androidx.compose.material3.SliderDefaults
import androidx.compose.material3.Text
import androidx.compose.material3.rememberModalBottomSheetState
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateMapOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.markio520.cloudymusic.data.audio.AbLoopState
import com.markio520.cloudymusic.data.audio.AdvancedPlaybackConfig
import com.markio520.cloudymusic.data.audio.AudioOutputDeviceType
import com.markio520.cloudymusic.data.audio.DeviceAudioProfile
import com.markio520.cloudymusic.data.audio.DuplicateCategory
import com.markio520.cloudymusic.data.audio.PlaybackBookmark
import com.markio520.cloudymusic.data.audio.RealAudioProbe
import com.markio520.cloudymusic.data.audio.ReplayGainMode
import com.markio520.cloudymusic.data.audio.SmartDuplicateAnalyzer
import com.markio520.cloudymusic.data.audio.SmartDuplicateGroup
import com.markio520.cloudymusic.data.audio.TagWriteResult
import com.markio520.cloudymusic.data.audio.TagWriteStatus
import com.markio520.cloudymusic.data.audio.TrackTagOverride
import com.markio520.cloudymusic.data.audio.VerifiedAudioInfo
import com.markio520.cloudymusic.model.TrackItem
import com.markio520.cloudymusic.ui.components.CircularIconButton
import com.markio520.cloudymusic.ui.components.CloudyDialog
import com.markio520.cloudymusic.ui.components.CloudyPrimaryButton
import com.markio520.cloudymusic.ui.components.CloudySecondaryButton
import com.markio520.cloudymusic.ui.components.CloudySwitch
import com.markio520.cloudymusic.ui.components.CloudyTextField
import com.markio520.cloudymusic.ui.components.CoverArt
import com.markio520.cloudymusic.ui.components.DesktopSegmentedControl
import com.markio520.cloudymusic.ui.components.GlassCard
import com.markio520.cloudymusic.ui.components.QualityBadge
import com.markio520.cloudymusic.ui.components.TopMistWash
import com.markio520.cloudymusic.ui.components.formatDuration
import com.markio520.cloudymusic.ui.theme.CloudyCorners
import com.markio520.cloudymusic.ui.theme.CloudyTheme
import java.util.Locale
import kotlin.math.roundToInt

// =============================================================================
// H02 / H03: ProAudioControlSheet
// =============================================================================

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun ProAudioControlSheet(
    activeDeviceType: AudioOutputDeviceType,
    selectedDeviceProfile: DeviceAudioProfile,
    playbackConfig: AdvancedPlaybackConfig,
    abLoopState: AbLoopState,
    currentTrackKey: String,
    currentPositionMs: Long,
    bookmarks: List<PlaybackBookmark>,
    verifiedAudioInfo: VerifiedAudioInfo? = null,
    onDismiss: () -> Unit,
    onSelectDeviceProfile: (AudioOutputDeviceType) -> Unit,
    onUpdateDeviceProfile: (DeviceAudioProfile) -> Unit,
    onDisableDeviceEffects: (AudioOutputDeviceType) -> Unit,
    onResetDeviceProfile: (AudioOutputDeviceType) -> Unit,
    onUpdatePlaybackConfig: (AdvancedPlaybackConfig) -> Unit,
    onSetAbPointA: () -> Unit,
    onSetAbPointB: () -> Unit,
    onClearAbLoop: () -> Unit,
    onAddBookmark: (note: String) -> Unit,
    onSeekToBookmark: (PlaybackBookmark) -> Unit,
    onDeleteBookmark: (PlaybackBookmark) -> Unit,
) {
    val c = CloudyTheme.colors
    var bookmarkNote by remember { mutableStateOf("") }

    ModalBottomSheet(
        onDismissRequest = onDismiss,
        sheetState = rememberModalBottomSheetState(skipPartiallyExpanded = true),
        shape = RoundedCornerShape(topStart = CloudyCorners.Dialog, topEnd = CloudyCorners.Dialog),
        containerColor = if (c.isDark) Color(0xFF1A1A20) else Color(0xFFFAFAFC),
        contentColor = c.inkPrimary,
        dragHandle = {
            Box(
                modifier = Modifier
                    .padding(top = 10.dp, bottom = 6.dp)
                    .width(36.dp)
                    .height(4.dp)
                    .clip(CircleShape)
                    .background(c.inkMuted.copy(alpha = 0.35f)),
            )
        },
    ) {
        Column(
            modifier = Modifier
                .fillMaxWidth()
                .verticalScroll(rememberScrollState())
                .navigationBarsPadding()
                .padding(horizontal = 18.dp, vertical = 8.dp),
            verticalArrangement = Arrangement.spacedBy(14.dp),
        ) {
            // Sheet Header
            Row(
                modifier = Modifier.fillMaxWidth(),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.SpaceBetween,
            ) {
                Row(verticalAlignment = Alignment.CenterVertically) {
                    Icon(
                        imageVector = Icons.Rounded.Tune,
                        contentDescription = null,
                        tint = c.accent,
                        modifier = Modifier.size(22.dp),
                    )
                    Spacer(Modifier.width(8.dp))
                    Text(
                        text = "专业音频与播放控制",
                        style = MaterialTheme.typography.titleLarge,
                        color = c.inkPrimary,
                    )
                }
                CircularIconButton(
                    icon = Icons.Rounded.Close,
                    contentDescription = "关闭",
                    onClick = onDismiss,
                    size = 32.dp,
                    iconSize = 16.dp,
                )
            }

            // Optional H01 Verified Stream Info Card
            if (verifiedAudioInfo != null) {
                GlassCard(cornerRadius = CloudyCorners.Card, padding = 12.dp) {
                    Row(verticalAlignment = Alignment.CenterVertically) {
                        QualityBadge(label = verifiedAudioInfo.verifiedTier.badge)
                        Spacer(Modifier.width(8.dp))
                        Text(
                            text = RealAudioProbe.formatStreamVsPreferenceLabel(verifiedAudioInfo),
                            style = MaterialTheme.typography.bodyMedium,
                            color = if (verifiedAudioInfo.extensionMismatch) c.warn else c.inkPrimary,
                        )
                    }
                    if (verifiedAudioInfo.summaryNote.isNotBlank()) {
                        Spacer(Modifier.height(4.dp))
                        Text(
                            text = verifiedAudioInfo.summaryNote,
                            style = MaterialTheme.typography.labelMedium,
                            color = c.inkSecondary,
                        )
                    }
                }
            }

            // Output Device Status + Per-Device Profile Selector
            GlassCard(cornerRadius = CloudyCorners.Pane, padding = 14.dp) {
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.SpaceBetween,
                ) {
                    Row(verticalAlignment = Alignment.CenterVertically) {
                        Icon(
                            imageVector = deviceIcon(activeDeviceType),
                            contentDescription = null,
                            tint = c.accent,
                            modifier = Modifier.size(18.dp),
                        )
                        Spacer(Modifier.width(8.dp))
                        Column {
                            Text(
                                text = "按设备独立音效配置",
                                style = MaterialTheme.typography.titleMedium,
                                color = c.inkPrimary,
                            )
                            Text(
                                text = "当前输出设备: ${activeDeviceType.label}",
                                style = MaterialTheme.typography.labelMedium,
                                color = c.inkSecondary,
                            )
                        }
                    }
                }

                Spacer(Modifier.height(10.dp))

                DesktopSegmentedControl(
                    items = AudioOutputDeviceType.entries.map { it to it.label },
                    selected = selectedDeviceProfile.deviceType,
                    onSelect = onSelectDeviceProfile,
                    modifier = Modifier.fillMaxWidth(),
                )

                Spacer(Modifier.height(12.dp))

                // ReplayGain Mode
                Text(
                    text = "响度平衡 (ReplayGain)",
                    style = MaterialTheme.typography.labelMedium,
                    color = c.inkSecondary,
                )
                Spacer(Modifier.height(6.dp))
                DesktopSegmentedControl(
                    items = ReplayGainMode.entries.map { it to it.label },
                    selected = selectedDeviceProfile.replayGainMode,
                    onSelect = { mode ->
                        onUpdateDeviceProfile(selectedDeviceProfile.copy(replayGainMode = mode))
                    },
                    modifier = Modifier.fillMaxWidth(),
                )
                Spacer(Modifier.height(4.dp))
                Text(
                    text = selectedDeviceProfile.replayGainMode.description,
                    style = MaterialTheme.typography.labelMedium,
                    color = c.inkMuted,
                )

                Spacer(Modifier.height(10.dp))

                // Anti-clipping switch
                SettingToggleRow(
                    title = "防削波限幅保护",
                    subtitle = "防止增益叠加导致失真或音量骤增",
                    checked = selectedDeviceProfile.preventClipping,
                    onCheckedChange = { checked ->
                        onUpdateDeviceProfile(selectedDeviceProfile.copy(preventClipping = checked))
                    },
                )

                Spacer(Modifier.height(8.dp))

                // Preamp slider (-12dB ~ +12dB)
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.SpaceBetween,
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    Text(
                        text = "前置增益 (Preamp)",
                        style = MaterialTheme.typography.bodyMedium,
                        color = c.inkPrimary,
                    )
                    Text(
                        text = String.format(Locale.US, "%+.1f dB", selectedDeviceProfile.preampDb),
                        style = MaterialTheme.typography.labelMedium,
                        color = c.accent,
                    )
                }
                Slider(
                    value = selectedDeviceProfile.preampDb,
                    onValueChange = { value ->
                        val snapped = (value * 2f).roundToInt() / 2f
                        onUpdateDeviceProfile(selectedDeviceProfile.copy(preampDb = snapped))
                    },
                    valueRange = -12f..12f,
                    colors = SliderDefaults.colors(
                        thumbColor = c.accent,
                        activeTrackColor = c.accent,
                        inactiveTrackColor = c.segTrack,
                    ),
                )

                Spacer(Modifier.height(6.dp))

                // Quick disable & reset buttons
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.spacedBy(10.dp),
                ) {
                    CloudySecondaryButton(
                        label = "一键关闭音效",
                        icon = Icons.Rounded.Close,
                        onClick = { onDisableDeviceEffects(selectedDeviceProfile.deviceType) },
                        modifier = Modifier.weight(1f),
                    )
                    CloudySecondaryButton(
                        label = "恢复默认",
                        icon = Icons.Rounded.Refresh,
                        onClick = { onResetDeviceProfile(selectedDeviceProfile.deviceType) },
                        modifier = Modifier.weight(1f),
                    )
                }
            }

            // H03: Crossfade, Gapless & Long Audio Resume
            GlassCard(cornerRadius = CloudyCorners.Pane, padding = 14.dp) {
                Text(
                    text = "过渡与播放体验",
                    style = MaterialTheme.typography.titleMedium,
                    color = c.inkPrimary,
                )
                Spacer(Modifier.height(10.dp))

                val crossfadeSec = playbackConfig.crossfadeDurationMs / 1000f
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.SpaceBetween,
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    Text(
                        text = "交叉渐变时长",
                        style = MaterialTheme.typography.bodyMedium,
                        color = c.inkPrimary,
                    )
                    Text(
                        text = if (playbackConfig.crossfadeDurationMs == 0) "关闭" else "${crossfadeSec.roundToInt()} 秒",
                        style = MaterialTheme.typography.labelMedium,
                        color = c.accent,
                    )
                }
                Slider(
                    value = crossfadeSec,
                    onValueChange = { sec ->
                        val ms = (sec.roundToInt() * 1000).coerceIn(0, AdvancedPlaybackConfig.MAX_CROSSFADE_MS)
                        onUpdatePlaybackConfig(playbackConfig.copy(crossfadeDurationMs = ms))
                    },
                    valueRange = 0f..12f,
                    steps = 11,
                    colors = SliderDefaults.colors(
                        thumbColor = c.accent,
                        activeTrackColor = c.accent,
                        inactiveTrackColor = c.segTrack,
                    ),
                )

                HorizontalDivider(modifier = Modifier.padding(vertical = 8.dp), color = c.hairline)

                SettingToggleRow(
                    title = "连续专辑无缝衔接",
                    subtitle = "整张专辑连续播放时自动禁用交叉渐变，保持原声衔接",
                    checked = playbackConfig.albumGaplessEnabled,
                    onCheckedChange = { enabled ->
                        onUpdatePlaybackConfig(playbackConfig.copy(albumGaplessEnabled = enabled))
                    },
                )

                HorizontalDivider(modifier = Modifier.padding(vertical = 8.dp), color = c.hairline)

                SettingToggleRow(
                    title = "长音频进度记忆",
                    subtitle = "超过 ${playbackConfig.longAudioThresholdSec / 60} 分钟的播客/有声书自动记住断点",
                    checked = playbackConfig.longAudioResumeEnabled,
                    onCheckedChange = { enabled ->
                        onUpdatePlaybackConfig(playbackConfig.copy(longAudioResumeEnabled = enabled))
                    },
                )
            }

            // H03: A-B Loop Control
            GlassCard(cornerRadius = CloudyCorners.Pane, padding = 14.dp) {
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.SpaceBetween,
                ) {
                    Row(verticalAlignment = Alignment.CenterVertically) {
                        Icon(
                            imageVector = Icons.Rounded.Repeat,
                            contentDescription = null,
                            tint = if (abLoopState.isActive) c.accent else c.inkSecondary,
                            modifier = Modifier.size(18.dp),
                        )
                        Spacer(Modifier.width(8.dp))
                        Text(
                            text = "A-B 片段循环",
                            style = MaterialTheme.typography.titleMedium,
                            color = c.inkPrimary,
                        )
                    }
                    Text(
                        text = when {
                            abLoopState.isActive -> "${formatDuration(abLoopState.pointAMs ?: 0L)} → ${formatDuration(abLoopState.pointBMs ?: 0L)}"
                            abLoopState.pointAMs != null && abLoopState.trackKey == currentTrackKey -> "A: ${formatDuration(abLoopState.pointAMs)} · 待设 B 点"
                            else -> "当前 ${formatDuration(currentPositionMs)}"
                        },
                        style = MaterialTheme.typography.labelMedium,
                        color = if (abLoopState.isActive) c.accent else c.inkSecondary,
                    )
                }

                Spacer(Modifier.height(10.dp))

                Row(
                    modifier = Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.spacedBy(8.dp),
                ) {
                    CloudySecondaryButton(
                        label = "设为 A 点",
                        onClick = onSetAbPointA,
                        enabled = currentTrackKey.isNotBlank(),
                        modifier = Modifier.weight(1f),
                    )
                    CloudyPrimaryButton(
                        label = "设为 B 点",
                        onClick = onSetAbPointB,
                        enabled = currentTrackKey.isNotBlank() &&
                            abLoopState.trackKey == currentTrackKey &&
                            abLoopState.pointAMs != null &&
                            AbLoopState.validatePoints(abLoopState.pointAMs, currentPositionMs),
                        modifier = Modifier.weight(1f),
                    )
                    CloudySecondaryButton(
                        label = "清除",
                        onClick = onClearAbLoop,
                        enabled = abLoopState.pointAMs != null || abLoopState.pointBMs != null,
                    )
                }
                Spacer(Modifier.height(4.dp))
                Text(
                    text = "提示: B 点需晚于 A 点至少 1 秒以上",
                    style = MaterialTheme.typography.labelMedium,
                    color = c.inkMuted,
                )
            }

            // H03: Playback Bookmarks
            GlassCard(cornerRadius = CloudyCorners.Pane, padding = 14.dp) {
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.SpaceBetween,
                ) {
                    Row(verticalAlignment = Alignment.CenterVertically) {
                        Icon(
                            imageVector = Icons.Rounded.BookmarkBorder,
                            contentDescription = null,
                            tint = c.accent,
                            modifier = Modifier.size(18.dp),
                        )
                        Spacer(Modifier.width(8.dp))
                        Text(
                            text = "播放书签 (${bookmarks.size})",
                            style = MaterialTheme.typography.titleMedium,
                            color = c.inkPrimary,
                        )
                    }
                    Text(
                        text = formatDuration(currentPositionMs),
                        style = MaterialTheme.typography.labelMedium,
                        color = c.inkSecondary,
                    )
                }

                Spacer(Modifier.height(10.dp))

                Row(
                    modifier = Modifier.fillMaxWidth(),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(8.dp),
                ) {
                    CloudyTextField(
                        value = bookmarkNote,
                        onValueChange = { bookmarkNote = it },
                        placeholder = "输入书签备注（如：副歌、吉他独奏）",
                        modifier = Modifier.weight(1f),
                    )
                    CloudyPrimaryButton(
                        label = "添加",
                        icon = Icons.Rounded.BookmarkAdd,
                        enabled = currentTrackKey.isNotBlank(),
                        onClick = {
                            onAddBookmark(bookmarkNote)
                            bookmarkNote = ""
                        },
                    )
                }

                if (bookmarks.isNotEmpty()) {
                    Spacer(Modifier.height(10.dp))
                    Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
                        bookmarks.forEach { bm ->
                            Row(
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .clip(RoundedCornerShape(CloudyCorners.Card))
                                    .background(c.surfaceElevated)
                                    .clickable { onSeekToBookmark(bm) }
                                    .padding(horizontal = 12.dp, vertical = 9.dp),
                                verticalAlignment = Alignment.CenterVertically,
                            ) {
                                Text(
                                    text = formatDuration(bm.positionMs),
                                    style = MaterialTheme.typography.labelMedium.copy(fontWeight = FontWeight.Bold),
                                    color = c.accent,
                                )
                                Spacer(Modifier.width(10.dp))
                                Text(
                                    text = bm.note,
                                    style = MaterialTheme.typography.bodyMedium,
                                    color = c.inkPrimary,
                                    maxLines = 1,
                                    overflow = TextOverflow.Ellipsis,
                                    modifier = Modifier.weight(1f),
                                )
                                IconButton(
                                    onClick = { onDeleteBookmark(bm) },
                                    modifier = Modifier.size(28.dp),
                                ) {
                                    Icon(
                                        imageVector = Icons.Rounded.DeleteOutline,
                                        contentDescription = "删除书签",
                                        tint = c.inkMuted,
                                        modifier = Modifier.size(16.dp),
                                    )
                                }
                            }
                        }
                    }
                }
            }

            Spacer(Modifier.height(8.dp))
        }
    }
}

// =============================================================================
// H04: TrackTagEditorScreen
// =============================================================================

@Composable
fun TrackTagEditorScreen(
    track: TrackItem,
    existingOverride: TrackTagOverride? = null,
    hasBackupFile: Boolean = false,
    lastWriteResult: TagWriteResult? = null,
    onBack: () -> Unit,
    onSave: (override: TrackTagOverride, writeBackToFile: Boolean) -> Unit,
    onResetOverride: (() -> Unit)? = null,
    onRestoreBackup: (() -> Unit)? = null,
) {
    val c = CloudyTheme.colors

    var title by remember(track.identityKey, existingOverride) {
        mutableStateOf(existingOverride?.title?.ifBlank { track.title } ?: track.title)
    }
    var artist by remember(track.identityKey, existingOverride) {
        mutableStateOf(existingOverride?.artist?.ifBlank { track.artist } ?: track.artist)
    }
    var album by remember(track.identityKey, existingOverride) {
        mutableStateOf(existingOverride?.album?.ifBlank { track.album } ?: track.album)
    }
    var albumArtist by remember(track.identityKey, existingOverride) {
        mutableStateOf(existingOverride?.albumArtist.orEmpty())
    }
    var year by remember(track.identityKey, existingOverride) {
        mutableStateOf(existingOverride?.year.orEmpty())
    }
    var genre by remember(track.identityKey, existingOverride) {
        mutableStateOf(existingOverride?.genre.orEmpty())
    }
    var trackNumber by remember(track.identityKey, existingOverride) {
        mutableStateOf(existingOverride?.trackNumber.orEmpty())
    }
    var discNumber by remember(track.identityKey, existingOverride) {
        mutableStateOf(existingOverride?.discNumber.orEmpty())
    }
    var customCoverUri by remember(track.identityKey, existingOverride) {
        mutableStateOf(existingOverride?.customCoverUri?.ifBlank { track.coverUri } ?: track.coverUri)
    }
    var customLyricsPath by remember(track.identityKey, existingOverride) {
        mutableStateOf(existingOverride?.customLyricsPath.orEmpty())
    }
    var authorizeWriteBack by remember(track.identityKey) { mutableStateOf(false) }
    val context = LocalContext.current
    fun keepAccess(uri: android.net.Uri, update: (String) -> Unit) {
        runCatching {
            context.contentResolver.takePersistableUriPermission(uri, android.content.Intent.FLAG_GRANT_READ_URI_PERMISSION)
            update(uri.toString())
        }.onFailure { android.widget.Toast.makeText(context, "无法保留文件访问权限", android.widget.Toast.LENGTH_SHORT).show() }
    }
    val coverPicker = rememberLauncherForActivityResult(ActivityResultContracts.OpenDocument()) { uri ->
        if (uri != null) keepAccess(uri) { customCoverUri = it }
    }
    val lyricsPicker = rememberLauncherForActivityResult(ActivityResultContracts.OpenDocument()) { uri ->
        if (uri != null) keepAccess(uri) { customLyricsPath = it }
    }

    Box(
        modifier = Modifier
            .fillMaxSize()
            .background(c.background),
    ) {
        TopMistWash()

        Column(
            modifier = Modifier
                .fillMaxSize()
                .statusBarsPadding()
                .navigationBarsPadding(),
        ) {
            // Top bar
            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(horizontal = 14.dp, vertical = 10.dp),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                CircularIconButton(
                    icon = Icons.AutoMirrored.Rounded.ArrowBack,
                    contentDescription = "返回",
                    onClick = onBack,
                )
                Spacer(Modifier.width(12.dp))
                Column(modifier = Modifier.weight(1f)) {
                    Text(
                        text = "编辑歌曲标签",
                        style = MaterialTheme.typography.titleLarge,
                        color = c.inkPrimary,
                    )
                    Text(
                        text = "默认保存为 Cloudy 内部标签，不改动原音频文件",
                        style = MaterialTheme.typography.labelMedium,
                        color = c.inkSecondary,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                    )
                }
                if (onResetOverride != null && existingOverride != null) {
                    CloudySecondaryButton(
                        label = "还原",
                        onClick = onResetOverride,
                    )
                }
            }

            Column(
                modifier = Modifier
                    .weight(1f)
                    .verticalScroll(rememberScrollState())
                    .padding(horizontal = 16.dp, vertical = 6.dp),
                verticalArrangement = Arrangement.spacedBy(12.dp),
            ) {
                // Preview header card
                GlassCard(cornerRadius = CloudyCorners.Pane, padding = 14.dp) {
                    Row(verticalAlignment = Alignment.CenterVertically) {
                        CoverArt(
                            coverUri = customCoverUri,
                            size = 56.dp,
                            cornerRadius = 14.dp,
                            seed = title + artist,
                        )
                        Spacer(Modifier.width(12.dp))
                        Column(modifier = Modifier.weight(1f)) {
                            Text(
                                text = title.ifBlank { track.title },
                                style = MaterialTheme.typography.titleMedium.copy(fontWeight = FontWeight.Bold),
                                color = c.inkPrimary,
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis,
                            )
                            Spacer(Modifier.height(3.dp))
                            Row(verticalAlignment = Alignment.CenterVertically) {
                                QualityBadge(label = track.qualityBadge)
                                Spacer(Modifier.width(6.dp))
                                Text(
                                    text = "${artist.ifBlank { track.artist }} · ${album.ifBlank { "未知专辑" }}",
                                    style = MaterialTheme.typography.bodyMedium,
                                    color = c.inkSecondary,
                                    maxLines = 1,
                                    overflow = TextOverflow.Ellipsis,
                                )
                            }
                        }
                    }
                }

                // Result banner if any
                if (lastWriteResult != null) {
                    val isOk = lastWriteResult.status == TagWriteStatus.SAVED_INTERNAL_ONLY ||
                        lastWriteResult.status == TagWriteStatus.WRITTEN_WITH_BACKUP
                    val bannerTint = if (isOk) c.emerald else c.warn
                    Row(
                        modifier = Modifier
                            .fillMaxWidth()
                            .clip(RoundedCornerShape(CloudyCorners.Card))
                            .background(bannerTint.copy(alpha = 0.12f))
                            .border(1.dp, bannerTint.copy(alpha = 0.30f), RoundedCornerShape(CloudyCorners.Card))
                            .padding(horizontal = 12.dp, vertical = 10.dp),
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        Icon(
                            imageVector = if (isOk) Icons.Rounded.CheckCircle else Icons.Rounded.Info,
                            contentDescription = null,
                            tint = bannerTint,
                            modifier = Modifier.size(18.dp),
                        )
                        Spacer(Modifier.width(8.dp))
                        Text(
                            text = lastWriteResult.message,
                            style = MaterialTheme.typography.bodyMedium,
                            color = c.inkPrimary,
                        )
                    }
                }

                // Core metadata fields
                GlassCard(cornerRadius = CloudyCorners.Pane, padding = 14.dp) {
                    Text(
                        text = "基础曲目信息",
                        style = MaterialTheme.typography.titleMedium,
                        color = c.inkPrimary,
                    )
                    Spacer(Modifier.height(10.dp))

                    LabeledField("歌名", title, { title = it }, "输入歌曲名称")
                    Spacer(Modifier.height(10.dp))
                    LabeledField("歌手", artist, { artist = it }, "输入演唱者")
                    Spacer(Modifier.height(10.dp))
                    LabeledField("专辑", album, { album = it }, "输入专辑名称")
                    Spacer(Modifier.height(10.dp))
                    LabeledField("专辑艺术家", albumArtist, { albumArtist = it }, "可选，如群星/原声带")
                    Spacer(Modifier.height(10.dp))

                    Row(horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                        Column(modifier = Modifier.weight(1f)) {
                            LabeledField("年份", year, { year = it }, "如 2024")
                        }
                        Column(modifier = Modifier.weight(1f)) {
                            LabeledField("流派", genre, { genre = it }, "如 流行 / 爵士")
                        }
                    }
                    Spacer(Modifier.height(10.dp))
                    Row(horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                        Column(modifier = Modifier.weight(1f)) {
                            LabeledField("曲目号", trackNumber, { trackNumber = it }, "如 1/12")
                        }
                        Column(modifier = Modifier.weight(1f)) {
                            LabeledField("碟号", discNumber, { discNumber = it }, "如 1/1")
                        }
                    }
                }

                // Custom cover & local lyrics binding
                GlassCard(cornerRadius = CloudyCorners.Pane, padding = 14.dp) {
                    Text(
                        text = "封面与本地歌词绑定",
                        style = MaterialTheme.typography.titleMedium,
                        color = c.inkPrimary,
                    )
                    Spacer(Modifier.height(10.dp))

                    Row(
                        modifier = Modifier.fillMaxWidth(),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(8.dp),
                    ) {
                        Text(if (customCoverUri.isBlank()) "未设置封面" else "更换封面", color = c.inkPrimary, modifier = Modifier.weight(1f))
                        CircularIconButton(
                            icon = Icons.Rounded.Image, contentDescription = "选择封面",
                            onClick = { coverPicker.launch(arrayOf("image/*")) },
                        )
                    }
                    Row(
                        modifier = Modifier.fillMaxWidth(),
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        Text(if (customLyricsPath.isBlank()) "绑定本地歌词" else "重新选择歌词", color = c.inkPrimary, modifier = Modifier.weight(1f))
                        CircularIconButton(
                            icon = Icons.Rounded.Lyrics, contentDescription = "选择歌词文件",
                            onClick = { lyricsPicker.launch(arrayOf("text/*", "application/octet-stream", "application/x-lrc")) },
                        )
                    }
                }

                // Safe file write-back consent card
                GlassCard(cornerRadius = CloudyCorners.Pane, padding = 14.dp) {
                    Row(verticalAlignment = Alignment.CenterVertically) {
                        Icon(
                            imageVector = Icons.Rounded.Shield,
                            contentDescription = null,
                            tint = c.accent,
                            modifier = Modifier.size(18.dp),
                        )
                        Spacer(Modifier.width(8.dp))
                        Text(
                            text = "写入策略与原文件保护",
                            style = MaterialTheme.typography.titleMedium,
                            color = c.inkPrimary,
                        )
                    }
                    Spacer(Modifier.height(6.dp))
                    Text(
                        text = "默认仅保存至 Cloudy 内部自定义标签库，安全无损。仅在你明确开启下方开关时，才会在支持格式下尝试写回原文件。",
                        style = MaterialTheme.typography.bodyMedium,
                        color = c.inkSecondary,
                    )
                    Spacer(Modifier.height(10.dp))

                    SettingToggleRow(
                        title = "授权同时写回原音频文件",
                        subtitle = "写入前自动创建 .cloudy.bak 备份；只读或不支持格式将自动仅存内部标签",
                        checked = authorizeWriteBack,
                        onCheckedChange = { authorizeWriteBack = it },
                    )

                    if (hasBackupFile && onRestoreBackup != null) {
                        Spacer(Modifier.height(10.dp))
                        CloudySecondaryButton(
                            label = "从 .cloudy.bak 一键恢复原文件",
                            icon = Icons.Rounded.Restore,
                            onClick = onRestoreBackup,
                            modifier = Modifier.fillMaxWidth(),
                        )
                    }
                }

                Spacer(Modifier.height(8.dp))
            }

            // Footer save button
            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .background(c.navBarSurface)
                    .border(0.75.dp, c.hairline)
                    .padding(horizontal = 16.dp, vertical = 12.dp),
                horizontalArrangement = Arrangement.spacedBy(10.dp),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                CloudySecondaryButton(
                    label = "取消",
                    onClick = onBack,
                    modifier = Modifier.weight(0.38f),
                )
                CloudyPrimaryButton(
                    label = if (authorizeWriteBack) "保存并安全写回" else "保存内部标签",
                    icon = Icons.Rounded.Save,
                    onClick = {
                        val override = TrackTagOverride(
                            identityKey = track.identityKey,
                            title = title.trim(),
                            artist = artist.trim(),
                            album = album.trim(),
                            albumArtist = albumArtist.trim(),
                            year = year.trim(),
                            genre = genre.trim(),
                            trackNumber = trackNumber.trim(),
                            discNumber = discNumber.trim(),
                            customCoverUri = customCoverUri.trim(),
                            customLyricsPath = customLyricsPath.trim(),
                            updatedAtMs = System.currentTimeMillis(),
                        )
                        onSave(override, authorizeWriteBack)
                        authorizeWriteBack = false
                    },
                    modifier = Modifier.weight(0.62f),
                )
            }
        }
    }
}

// =============================================================================
// H05: SmartDuplicateManagerScreen
// =============================================================================

@Composable
fun SmartDuplicateManagerScreen(
    groups: List<SmartDuplicateGroup>,
    onBack: () -> Unit,
    onKeepTrackAndRemoveOthers: (
        group: SmartDuplicateGroup,
        keepTrack: TrackItem,
        removeTracks: List<TrackItem>,
    ) -> Unit,
) {
    val c = CloudyTheme.colors
    var selectedCategory by remember { mutableStateOf<DuplicateCategory?>(null) }
    val selectedKeepMap = remember { mutableStateMapOf<String, String>() }
    var pendingConfirm by remember { mutableStateOf<Triple<SmartDuplicateGroup, TrackItem, List<TrackItem>>?>(null) }

    val filteredGroups = remember(groups, selectedCategory) {
        if (selectedCategory == null) groups else groups.filter { it.category == selectedCategory }
    }
    val categoryCounts = remember(groups) {
        groups.groupingBy { it.category }.eachCount()
    }

    Box(
        modifier = Modifier
            .fillMaxSize()
            .background(c.background),
    ) {
        TopMistWash()

        Column(
            modifier = Modifier
                .fillMaxSize()
                .statusBarsPadding()
                .navigationBarsPadding(),
        ) {
            // Top bar
            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(horizontal = 14.dp, vertical = 10.dp),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                CircularIconButton(
                    icon = Icons.AutoMirrored.Rounded.ArrowBack,
                    contentDescription = "返回",
                    onClick = onBack,
                )
                Spacer(Modifier.width(12.dp))
                Column(modifier = Modifier.weight(1f)) {
                    Text(
                        text = "重复歌曲智能整理",
                        style = MaterialTheme.typography.titleLarge,
                        color = c.inkPrimary,
                    )
                    Text(
                        text = "共发现 ${groups.size} 组重复或易混淆曲目",
                        style = MaterialTheme.typography.labelMedium,
                        color = c.inkSecondary,
                    )
                }
            }

            // Safety guarantee banner
            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(horizontal = 16.dp, vertical = 4.dp)
                    .clip(RoundedCornerShape(CloudyCorners.Card))
                    .background(c.accentSoft)
                    .border(1.dp, c.accent.copy(alpha = 0.22f), RoundedCornerShape(CloudyCorners.Card))
                    .padding(horizontal = 12.dp, vertical = 9.dp),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Icon(
                    imageVector = Icons.Rounded.Shield,
                    contentDescription = null,
                    tint = c.accent,
                    modifier = Modifier.size(17.dp),
                )
                Spacer(Modifier.width(8.dp))
                Text(
                    text = "所有整理操作均需人工确认，绝不自动删除你的任何本地或云端音频文件。",
                    style = MaterialTheme.typography.bodyMedium,
                    color = c.inkPrimary,
                )
            }

            // 6-category horizontal filter chips
            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .horizontalScroll(rememberScrollState())
                    .padding(horizontal = 16.dp, vertical = 8.dp),
                horizontalArrangement = Arrangement.spacedBy(8.dp),
            ) {
                CategoryFilterChip(
                    label = "全部 (${groups.size})",
                    selected = selectedCategory == null,
                    onClick = { selectedCategory = null },
                )
                DuplicateCategory.entries.forEach { cat ->
                    val count = categoryCounts[cat] ?: 0
                    CategoryFilterChip(
                        label = "${cat.label} ($count)",
                        selected = selectedCategory == cat,
                        onClick = { selectedCategory = cat },
                    )
                }
            }

            if (filteredGroups.isEmpty()) {
                Box(
                    modifier = Modifier
                        .weight(1f)
                        .fillMaxWidth()
                        .padding(32.dp),
                    contentAlignment = Alignment.Center,
                ) {
                    Column(horizontalAlignment = Alignment.CenterHorizontally) {
                        Icon(
                            imageVector = Icons.Rounded.LibraryMusic,
                            contentDescription = null,
                            tint = c.inkMuted,
                            modifier = Modifier.size(44.dp),
                        )
                        Spacer(Modifier.height(10.dp))
                        Text(
                            text = if (groups.isEmpty()) "曲库非常整洁，未发现重复曲目" else "该分类下暂无重复曲目",
                            style = MaterialTheme.typography.titleMedium,
                            color = c.inkSecondary,
                        )
                    }
                }
            } else {
                LazyColumn(
                    modifier = Modifier.weight(1f),
                    contentPadding = PaddingValues(horizontal = 16.dp, vertical = 6.dp),
                    verticalArrangement = Arrangement.spacedBy(12.dp),
                ) {
                    items(filteredGroups, key = { it.id }) { group ->
                        val suggestedKeep = remember(group) {
                            SmartDuplicateAnalyzer.suggestBestTrackToKeep(group) ?: group.tracks.first()
                        }
                        val chosenKeepId = selectedKeepMap[group.id] ?: suggestedKeep.identityKey
                        val chosenKeep = group.tracks.firstOrNull { it.identityKey == chosenKeepId } ?: suggestedKeep

                        DuplicateGroupCard(
                            group = group,
                            suggestedKeepKey = suggestedKeep.identityKey,
                            selectedKeepKey = chosenKeep.identityKey,
                            onSelectKeep = { key -> selectedKeepMap[group.id] = key },
                            onRequestKeepAndRemove = {
                                val toRemove = group.tracks.filterNot { it.identityKey == chosenKeep.identityKey }
                                if (toRemove.isNotEmpty()) {
                                    pendingConfirm = Triple(group, chosenKeep, toRemove)
                                }
                            },
                        )
                    }
                }
            }
        }
    }

    // Manual confirmation dialog before removing redundant entries from library list
    pendingConfirm?.let { (group, keepTrack, removeTracks) ->
        CloudyDialog(
            title = "确认保留所选曲目？",
            subtitle = "将保留「${keepTrack.title}」(${keepTrack.qualityBadge})，并从曲库列表中移出其余 ${removeTracks.size} 项。此操作不会自动删除磁盘原文件。",
            onDismissRequest = { pendingConfirm = null },
            confirmLabel = "确认保留并移出其余",
            isDanger = true,
            onConfirm = {
                pendingConfirm = null
                onKeepTrackAndRemoveOthers(group, keepTrack, removeTracks)
            },
        ) {
            Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
                Text(
                    text = "将移出以下 ${removeTracks.size} 项：",
                    style = MaterialTheme.typography.labelMedium,
                    color = c.inkSecondary,
                )
                removeTracks.take(4).forEach { item ->
                    Text(
                        text = "• ${item.title} - ${item.artist} (${formatTrackTechMeta(item)})",
                        style = MaterialTheme.typography.bodyMedium,
                        color = c.inkPrimary,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                    )
                }
                if (removeTracks.size > 4) {
                    Text(
                        text = "… 等共 ${removeTracks.size} 项",
                        style = MaterialTheme.typography.labelMedium,
                        color = c.inkMuted,
                    )
                }
            }
        }
    }
}

@Composable
private fun DuplicateGroupCard(
    group: SmartDuplicateGroup,
    suggestedKeepKey: String,
    selectedKeepKey: String,
    onSelectKeep: (String) -> Unit,
    onRequestKeepAndRemove: () -> Unit,
) {
    val c = CloudyTheme.colors
    GlassCard(cornerRadius = CloudyCorners.Pane, padding = 14.dp) {
        Row(
            modifier = Modifier.fillMaxWidth(),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.SpaceBetween,
        ) {
            Box(
                modifier = Modifier
                    .clip(CircleShape)
                    .background(c.accentSoft)
                    .padding(horizontal = 10.dp, vertical = 3.dp),
            ) {
                Text(
                    text = group.category.label,
                    style = MaterialTheme.typography.labelSmall,
                    color = c.accent,
                )
            }
            Text(
                text = "${group.tracks.size} 项对比",
                style = MaterialTheme.typography.labelMedium,
                color = c.inkMuted,
            )
        }

        Spacer(Modifier.height(6.dp))
        Text(
            text = group.reason,
            style = MaterialTheme.typography.bodyMedium,
            color = c.inkSecondary,
        )
        Spacer(Modifier.height(10.dp))

        Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
            group.tracks.forEach { track ->
                val isSelected = track.identityKey == selectedKeepKey
                val isSuggested = track.identityKey == suggestedKeepKey
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .clip(RoundedCornerShape(CloudyCorners.Card))
                        .background(if (isSelected) c.accentSoft else c.surfaceElevated)
                        .border(
                            width = if (isSelected) 1.2.dp else 0.75.dp,
                            color = if (isSelected) c.accent.copy(alpha = 0.6f) else c.hairline,
                            shape = RoundedCornerShape(CloudyCorners.Card),
                        )
                        .clickable { onSelectKeep(track.identityKey) }
                        .padding(horizontal = 10.dp, vertical = 9.dp),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    Icon(
                        imageVector = if (isSelected) Icons.Rounded.CheckCircle else Icons.Rounded.RadioButtonUnchecked,
                        contentDescription = null,
                        tint = if (isSelected) c.accent else c.inkMuted,
                        modifier = Modifier.size(19.dp),
                    )
                    Spacer(Modifier.width(9.dp))
                    CoverArt(
                        coverUri = track.coverUri,
                        size = 40.dp,
                        cornerRadius = 10.dp,
                        seed = track.title + track.artist,
                    )
                    Spacer(Modifier.width(10.dp))
                    Column(modifier = Modifier.weight(1f)) {
                        Row(verticalAlignment = Alignment.CenterVertically) {
                            Text(
                                text = track.title,
                                style = MaterialTheme.typography.titleMedium.copy(fontWeight = FontWeight.SemiBold),
                                color = c.inkPrimary,
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis,
                                modifier = Modifier.weight(1f, fill = false),
                            )
                            if (isSuggested) {
                                Spacer(Modifier.width(6.dp))
                                Text(
                                    text = "推荐保留",
                                    fontSize = 10.sp,
                                    fontWeight = FontWeight.Bold,
                                    color = c.emerald,
                                    modifier = Modifier
                                        .clip(RoundedCornerShape(4.dp))
                                        .background(c.emerald.copy(alpha = 0.14f))
                                        .padding(horizontal = 5.dp, vertical = 1.dp),
                                )
                            }
                        }
                        Spacer(Modifier.height(2.dp))
                        Row(verticalAlignment = Alignment.CenterVertically) {
                            QualityBadge(label = track.qualityBadge)
                            Spacer(Modifier.width(6.dp))
                            Text(
                                text = "${track.artist}${if (track.album.isNotBlank()) " · ${track.album}" else ""}",
                                style = MaterialTheme.typography.bodyMedium,
                                color = c.inkSecondary,
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis,
                            )
                        }
                        Spacer(Modifier.height(2.dp))
                        Text(
                            text = formatTrackTechMeta(track),
                            style = MaterialTheme.typography.labelMedium,
                            color = c.inkMuted,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis,
                        )
                    }
                }
            }
        }

        Spacer(Modifier.height(10.dp))

        Row(
            modifier = Modifier.fillMaxWidth(),
            horizontalArrangement = Arrangement.End,
        ) {
            CloudyPrimaryButton(
                label = "保留此项并移出其余",
                onClick = onRequestKeepAndRemove,
            )
        }
    }
}

// =============================================================================
// Private Helpers
// =============================================================================

@Composable
private fun SettingToggleRow(
    title: String,
    subtitle: String,
    checked: Boolean,
    onCheckedChange: (Boolean) -> Unit,
) {
    val c = CloudyTheme.colors
    Row(
        modifier = Modifier
            .fillMaxWidth()
            .clickable { onCheckedChange(!checked) }
            .padding(vertical = 2.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Column(modifier = Modifier.weight(1f)) {
            Text(
                text = title,
                style = MaterialTheme.typography.bodyLarge.copy(fontWeight = FontWeight.Medium),
                color = c.inkPrimary,
            )
            if (subtitle.isNotBlank()) {
                Spacer(Modifier.height(2.dp))
                Text(
                    text = subtitle,
                    style = MaterialTheme.typography.labelMedium,
                    color = c.inkSecondary,
                )
            }
        }
        Spacer(Modifier.width(12.dp))
        CloudySwitch(checked = checked, onCheckedChange = onCheckedChange)
    }
}

@Composable
private fun LabeledField(
    label: String,
    value: String,
    onValueChange: (String) -> Unit,
    placeholder: String,
) {
    val c = CloudyTheme.colors
    Text(
        text = label,
        style = MaterialTheme.typography.labelMedium,
        color = c.inkSecondary,
    )
    Spacer(Modifier.height(5.dp))
    CloudyTextField(
        value = value,
        onValueChange = onValueChange,
        placeholder = placeholder,
    )
}

@Composable
private fun CategoryFilterChip(
    label: String,
    selected: Boolean,
    onClick: () -> Unit,
) {
    val c = CloudyTheme.colors
    Box(
        modifier = Modifier
            .clip(CircleShape)
            .background(if (selected) c.accent else c.surface)
            .border(
                width = 1.dp,
                color = if (selected) c.accent else c.hairline,
                shape = CircleShape,
            )
            .clickable(onClick = onClick)
            .padding(horizontal = 13.dp, vertical = 7.dp),
        contentAlignment = Alignment.Center,
    ) {
        Text(
            text = label,
            fontSize = 12.5.sp,
            fontWeight = if (selected) FontWeight.SemiBold else FontWeight.Medium,
            color = if (selected) c.accentOnSolid else c.inkPrimary,
            maxLines = 1,
        )
    }
}

private fun deviceIcon(type: AudioOutputDeviceType): ImageVector = when (type) {
    AudioOutputDeviceType.SPEAKER -> Icons.Rounded.Speaker
    AudioOutputDeviceType.WIRED_HEADSET -> Icons.Rounded.Headphones
    AudioOutputDeviceType.BLUETOOTH -> Icons.Rounded.BluetoothAudio
}

private fun formatTrackTechMeta(track: TrackItem): String = buildString {
    val sourceLabel = when {
        track.sourceId != "local" && track.sourceId.isNotBlank() -> track.sourceId
        track.identityKey.startsWith("local:ms:") -> "本机扫描"
        track.identityKey.startsWith("local:saf:") -> "手动导入"
        else -> "本地"
    }
    append(sourceLabel)
    if (track.format.isNotBlank()) append(" · ${track.format.uppercase(Locale.ROOT)}")
    if (track.sampleRateHz > 0) append(" · ${track.sampleRateHz / 1000}kHz")
    if (track.bitrateKbps > 0) append(" · ${track.bitrateKbps}kbps")
    if (track.durationMs > 0L) append(" · ${formatDuration(track.durationMs)}")
}
