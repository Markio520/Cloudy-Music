package com.markio520.cloudymusic.ui.player

import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.platform.LocalConfiguration
import com.markio520.cloudymusic.ui.components.CloudyTextField
import com.markio520.cloudymusic.ui.components.CloudyPrimaryButton
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import com.markio520.cloudymusic.ui.components.CloudySlider
import com.markio520.cloudymusic.ui.components.CloudySheet
import androidx.compose.ui.draw.drawBehind
import com.markio520.cloudymusic.ui.components.CloudyIcons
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
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.sizeIn
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.wrapContentHeight
import androidx.compose.foundation.selection.selectable
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.KeyboardOptions
import com.markio520.cloudymusic.ui.icons.Icons
import com.markio520.cloudymusic.ui.icons.automirrored.rounded.TrendingFlat
import com.markio520.cloudymusic.ui.icons.rounded.ContentCopy
import com.markio520.cloudymusic.ui.icons.rounded.DownloadDone
import com.markio520.cloudymusic.ui.icons.rounded.MusicNote
import com.markio520.cloudymusic.ui.icons.rounded.RepeatOne
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.Icon
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableFloatStateOf
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.platform.LocalClipboardManager
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.AnnotatedString
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.markio520.cloudymusic.data.LyricVersion
import com.markio520.cloudymusic.system.RingtoneKind
import com.markio520.cloudymusic.system.Ringtones
import com.markio520.cloudymusic.system.SystemShareAndShortcuts
import com.markio520.cloudymusic.ui.components.supportsRenderEffectBlur
import com.markio520.cloudymusic.ui.icons.rounded.Person
import com.markio520.cloudymusic.model.AudioQualityPreference
import com.markio520.cloudymusic.model.KaraokeStyle
import com.markio520.cloudymusic.model.LyricDisplayMode
import com.markio520.cloudymusic.model.PlayerStageStyle
import com.markio520.cloudymusic.model.LyricMotionStyle
import com.markio520.cloudymusic.model.LyricsUserPrefs
import com.markio520.cloudymusic.model.PlayMode
import com.markio520.cloudymusic.model.TrackItem
import com.markio520.cloudymusic.model.formatLyricsForCopy
import com.markio520.cloudymusic.playback.PlaybackController
import com.markio520.cloudymusic.playback.PlaybackUiState
import com.markio520.cloudymusic.playback.SleepTimerManager
import com.markio520.cloudymusic.playback.SleepTimerMode
import com.markio520.cloudymusic.playback.SleepTimerState
import com.markio520.cloudymusic.ui.components.CloudySwitch
import com.markio520.cloudymusic.overlay.FloatingLyricsConfig
import com.markio520.cloudymusic.ui.theme.CloudyCorners
import com.markio520.cloudymusic.ui.theme.CloudyTheme
import kotlin.math.abs
import kotlin.math.roundToInt

enum class PlayerMoreSubPanel {
    MENU,
    PLAY_MODE,
    SLEEP_TIMER,
    SPEED,
    LYRICS,
    STAGE_STYLE,
    QUALITY,
    RINGTONE,
    LYRIC_VERSIONS,
    LYRIC_STYLE,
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
    lyricsPrefs: LyricsUserPrefs,
    isDownloaded: Boolean,
    initialPanel: PlayerMoreSubPanel = PlayerMoreSubPanel.MENU,
    onDismiss: () -> Unit,
    onSelectPlayMode: (PlayMode) -> Unit,
    onStartSleepMinutes: (Int, Boolean) -> Unit,
    onStartSleepAfterCurrent: (Boolean) -> Unit,
    onStartSleepAfterTracks: (Int, Boolean) -> Unit,
    onToggleSleepFade: (Boolean) -> Unit,
    onExtendSleepTimer: () -> Unit,
    onCancelSleepTimer: () -> Unit,
    onSetSpeed: (Float, Boolean) -> Unit,
    onResetSpeed: () -> Unit,
    onBindLocalLyrics: () -> Unit,
    onUnbindLocalLyrics: () -> Unit,
    onSetLyricFontScale: (Float) -> Unit,
    onSetLyricDisplayMode: (LyricDisplayMode) -> Unit,
    onRefetchLyrics: () -> Unit,
    onCopyLyricsFeedback: (String) -> Unit,
    /** Result of the last action; repeated inside the lyrics panel, which covers the snackbar. */
    onOpenAudioEffects: () -> Unit,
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
    onSetLyricsCentered: (Boolean) -> Unit = {},
    /** Opens the small 时间偏移 bar of the player instead of this sheet. */
    onOpenOffsetBar: () -> Unit = {},
    floatingLyrics: FloatingLyricsConfig = FloatingLyricsConfig(),
    hasOverlayPermission: Boolean = false,
    onUpdateFloatingLyrics: (FloatingLyricsConfig) -> Unit = {},
    onRequestOverlayPermission: () -> Unit = {},
    /** 歌手 / 专辑 / 歌曲信息 under the song. */
    onOpenArtist: (TrackItem) -> Unit = {},
    onOpenAlbum: (TrackItem) -> Unit = {},
    onShowDetails: (TrackItem) -> Unit = {},
    onShareAudio: (TrackItem) -> Unit = {},
    onSetRingtone: (RingtoneKind) -> Unit = {},
    /** Null where the system gives no way to open its output panel. */
    onOpenOutputSwitcher: (() -> Unit)? = null,
    onUpdateLyricsPrefs: ((LyricsUserPrefs) -> LyricsUserPrefs) -> Unit = {},
    onExportLyrics: () -> Unit = {},
    loadLyricVersions: suspend (String) -> List<LyricVersion> = { emptyList() },
    loadPickedLyrics: suspend () -> String = { "" },
    onPickLyrics: (String) -> Unit = {},
    /** Shows the player's lyrics in a style not kept yet; null puts the kept one back. */
    onTryLyricStyle: (String?) -> Unit = {},
    /** Private FM only. */
    onFmDislike: (() -> Unit)? = null,
    onFmReduceArtist: () -> Unit = {},
) {
    val c = CloudyTheme.colors
    val context = androidx.compose.ui.platform.LocalContext.current
    // A whole file that is this song: not an online stream, and not one track cut out of an album file.
    val hasAudioFile = track.startMs == 0L && track.endMs == 0L &&
        (isDownloaded || SystemShareAndShortcuts.canShareAudioFile(track))
    val motionStyle = LyricMotionStyle.fromStorage(lyricsPrefs.motionStyle)
    var panel by remember(initialPanel) { mutableStateOf(initialPanel) }
    val clipboard = LocalClipboardManager.current

    CloudySheet(
        onDismiss = onDismiss,
        onBack = {
            val inSubPanel = panel != PlayerMoreSubPanel.MENU && initialPanel == PlayerMoreSubPanel.MENU
            if (inSubPanel) {
                panel = if (panel == PlayerMoreSubPanel.LYRIC_VERSIONS || panel == PlayerMoreSubPanel.LYRIC_STYLE) PlayerMoreSubPanel.LYRICS else PlayerMoreSubPanel.MENU
            }
            inSubPanel
        },
    ) {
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
                    // Narrow with large text: 歌曲信息 takes its own line, the five tiles wrap three to a row.
                    val tight = LocalConfiguration.current.screenWidthDp < 270 * LocalDensity.current.fontScale
                    fun go(open: (TrackItem) -> Unit) {
                        onDismiss()
                        open(track)
                    }
                    val artistChip: @Composable (Modifier) -> Unit = {
                        if (track.artist.isNotBlank()) SongChip(Icons.Rounded.Person, "歌手", it) { go(onOpenArtist) }
                    }
                    val albumChip: @Composable (Modifier) -> Unit = {
                        if (track.album.isNotBlank()) SongChip(CloudyIcons.Disc, "专辑", it) { go(onOpenAlbum) }
                    }
                    val chipEdges = Modifier.fillMaxWidth().padding(start = 16.dp, end = 16.dp, top = 10.dp)
                    if (tight) {
                        Column(chipEdges, verticalArrangement = Arrangement.spacedBy(8.dp)) {
                            if (track.artist.isNotBlank() || track.album.isNotBlank()) {
                                Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                                    artistChip(Modifier.weight(1f))
                                    albumChip(Modifier.weight(1f))
                                }
                            }
                            SongChip(CloudyIcons.Info, "歌曲信息", Modifier.fillMaxWidth()) { go(onShowDetails) }
                        }
                    } else {
                        Row(chipEdges, horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                            artistChip(Modifier.weight(1f))
                            albumChip(Modifier.weight(1f))
                            SongChip(CloudyIcons.Info, "歌曲信息", Modifier.weight(1f)) { go(onShowDetails) }
                        }
                    }
                    @OptIn(androidx.compose.foundation.layout.ExperimentalLayoutApi::class)
                    androidx.compose.foundation.layout.FlowRow(
                        Modifier.fillMaxWidth().padding(start = 16.dp, end = 16.dp, top = 12.dp, bottom = 6.dp),
                        horizontalArrangement = Arrangement.SpaceBetween,
                        verticalArrangement = Arrangement.spacedBy(10.dp),
                        maxItemsInEachRow = if (tight) 3 else 5,
                    ) {
                        val tile = if (tight) 96.dp else 64.dp
                        QuickTile(
                            icon = if (isDownloaded) Icons.Rounded.DownloadDone else CloudyIcons.Download,
                            label = if (isDownloaded) "已下载" else "下载",
                            width = tile,
                            onClick = {
                                onDownloadTrack()
                                onDismiss()
                            },
                        )
                        QuickTile(CloudyIcons.PlaylistAdd, "加到歌单", tile) {
                            onDismiss()
                            onAddToPlaylist()
                        }
                        QuickTile(CloudyIcons.Wave, "音效", tile) {
                            onDismiss()
                            onOpenAudioEffects()
                        }
                        QuickTile(CloudyIcons.Timer, if (sleepTimer.active) sleepTimer.summaryText else "定时关闭", tile) {
                            panel = PlayerMoreSubPanel.SLEEP_TIMER
                        }
                        QuickTile(CloudyIcons.Share, "分享…", tile) {
                            onDismiss()
                            onShareTrack()
                        }
                        // Keeps the second row's two tiles on the columns above.
                        if (tight) Spacer(Modifier.width(tile))
                    }
                    if (onFmDislike != null) {
                        val dislike: @Composable (Modifier) -> Unit = {
                            SongChip(CloudyIcons.Dislike, "不喜欢这首", it) { onDismiss(); onFmDislike() }
                        }
                        val reduce: @Composable (Modifier) -> Unit = {
                            SongChip(CloudyIcons.Dislike, "少推这位歌手", it) { onDismiss(); onFmReduceArtist() }
                        }
                        val edges = Modifier.fillMaxWidth().padding(start = 16.dp, end = 16.dp, top = 6.dp, bottom = 4.dp)
                        // Side by side, the longer label would touch the edges of its chip on a narrow screen with large text.
                        if (LocalConfiguration.current.screenWidthDp < 270 * LocalDensity.current.fontScale) {
                            Column(edges, verticalArrangement = Arrangement.spacedBy(8.dp)) {
                                dislike(Modifier.fillMaxWidth())
                                reduce(Modifier.fillMaxWidth())
                            }
                        } else {
                            Row(edges, horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                                dislike(Modifier.weight(1f))
                                reduce(Modifier.weight(1f))
                            }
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
                            value = if (motionStyle != LyricMotionStyle.CLASSIC) motionStyle.label
                            else if (lyricsPrefs.wholeLine) "整行亮起"
                            else if (lyricsPrefs.karaokeStyle == KaraokeStyle.OFF) lyricsPrefs.displayMode.label
                            else "逐字动效 · ${lyricsPrefs.karaokeStyle.label}",
                        ) { panel = PlayerMoreSubPanel.LYRICS }
                        if (onOpenOutputSwitcher != null) {
                            MenuValueRow("输出设备", "", divider = true) {
                                onDismiss()
                                onOpenOutputSwitcher()
                            }
                        }
                        if (hasAudioFile) {
                            if (Ringtones.supported) {
                                MenuValueRow("设为铃声", "", divider = true) { panel = PlayerMoreSubPanel.RINGTONE }
                            }
                            MenuValueRow("分享音频文件", "", divider = true) {
                                onDismiss()
                                onShareAudio(track)
                            }
                        }
                    }
                }

                PlayerMoreSubPanel.STAGE_STYLE -> {
                    SubPanelHeader("播放器样式", onBack = { panel = PlayerMoreSubPanel.MENU })
                    PlayerStageStyle.entries.forEach { style ->
                        ChoiceRow(
                            title = style.label,
                            subtitle = "",
                            selected = stageStyle == style,
                        ) {
                            onSelectStageStyle(style)
                            panel = PlayerMoreSubPanel.MENU
                        }
                    }
                }

                PlayerMoreSubPanel.QUALITY -> {
                    SubPanelHeader("音质", onBack = { panel = PlayerMoreSubPanel.MENU })
                    (AudioQualityPreference.entries - AudioQualityPreference.STANDARD).forEach { pref ->
                        ChoiceRow(title = pref.label, subtitle = "", selected = audioQuality == pref) {
                            onSelectAudioQuality(pref)
                            panel = PlayerMoreSubPanel.MENU
                        }
                    }
                }

                PlayerMoreSubPanel.PLAY_MODE -> {
                    SubPanelHeader("播放模式", onBack = { panel = PlayerMoreSubPanel.MENU })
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
                            Text(mode.label, fontSize = 14.sp, fontWeight = FontWeight.SemiBold, color = c.inkPrimary, modifier = Modifier.weight(1f))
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
                        onExtend = onExtendSleepTimer,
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

                PlayerMoreSubPanel.RINGTONE -> {
                    RingtonePanelContent(
                        onBack = { panel = PlayerMoreSubPanel.MENU },
                        onSet = { kind ->
                            onDismiss()
                            onSetRingtone(kind)
                        },
                    )
                }

                PlayerMoreSubPanel.LYRIC_VERSIONS -> {
                    LyricVersionsPanelContent(
                        defaultQuery = listOf(track.title, track.artist).filter { it.isNotBlank() }.joinToString(" "),
                        load = loadLyricVersions,
                        loadPicked = loadPickedLyrics,
                        onPick = onPickLyrics,
                        onChooseFile = {
                            onDismiss()
                            onBindLocalLyrics()
                        },
                        onBack = { panel = PlayerMoreSubPanel.LYRICS },
                    )
                }

                PlayerMoreSubPanel.LYRIC_STYLE -> {
                    LyricStylePanel(
                        prefs = lyricsPrefs,
                        onTry = onTryLyricStyle,
                        onSave = { id -> onUpdateLyricsPrefs { it.copy(motionStyle = id) } },
                        onClose = { panel = PlayerMoreSubPanel.LYRICS },
                        lines = playback.lyrics,
                        plain = playback.lyricsPlain,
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
                        onOpenOffset = {
                            onDismiss()
                            onOpenOffsetBar()
                        },
                        onSetCentered = onSetLyricsCentered,
                        onSetFontScale = onSetLyricFontScale,
                        onSetDisplayMode = onSetLyricDisplayMode,
                        onSetKaraokeStyle = onSetKaraokeStyle,
                        onRefetch = onRefetchLyrics,
                        onUpdatePrefs = onUpdateLyricsPrefs,
                        canBlur = remember { supportsRenderEffectBlur(context) },
                        onPickVersion = { panel = PlayerMoreSubPanel.LYRIC_VERSIONS },
                        onPickStyle = { panel = PlayerMoreSubPanel.LYRIC_STYLE },
                        onExport = onExportLyrics,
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
            }
            Spacer(Modifier.height(if (menu) 18.dp else 10.dp))
        }
    }
}

@Composable
private fun QuickTile(icon: ImageVector, label: String, width: androidx.compose.ui.unit.Dp = 64.dp, onClick: () -> Unit) {
    val c = CloudyTheme.colors
    Column(
        modifier = Modifier
            .width(width)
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
        Text(label, fontSize = 11.5.sp, color = c.inkSecondary, maxLines = if (width > 64.dp) 2 else 1, overflow = TextOverflow.Ellipsis,
            textAlign = androidx.compose.ui.text.style.TextAlign.Center)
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
    var level by remember(audio) { mutableIntStateOf(audio.getStreamVolume(android.media.AudioManager.STREAM_MUSIC)) }
    var dragging by remember(audio) { mutableStateOf(false) }
    var dragFraction by remember(audio) { mutableFloatStateOf(0f) }
    androidx.compose.runtime.DisposableEffect(audio) {
        val observer = object : android.database.ContentObserver(android.os.Handler(android.os.Looper.getMainLooper())) {
            override fun onChange(selfChange: Boolean) {
                level = audio.getStreamVolume(android.media.AudioManager.STREAM_MUSIC)
            }
        }
        // Some systems refuse this. The slider then only misses changes made with the volume keys.
        runCatching { context.contentResolver.registerContentObserver(android.provider.Settings.System.CONTENT_URI, true, observer) }
        onDispose { runCatching { context.contentResolver.unregisterContentObserver(observer) } }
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
        CloudySlider(
            value = if (dragging) dragFraction else level.toFloat() / max,
            onValueChange = { frac ->
                dragging = true
                dragFraction = frac
                apply(frac)
            },
            onValueChangeFinished = { dragging = false },
            modifier = Modifier.weight(1f),
        )
    }
}

@Composable
internal fun SubPanelHeader(title: String, onBack: () -> Unit) {
    val c = CloudyTheme.colors
    Row(
        modifier = Modifier.fillMaxWidth(),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.SpaceBetween,
    ) {
        Text(title, fontSize = 16.sp, fontWeight = FontWeight.Bold, color = c.inkPrimary)
        TextButton(onClick = onBack) { Text("返回", color = c.accentInk) }
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
internal fun SleepTimerPanelContent(
    state: SleepTimerState,
    onBack: () -> Unit,
    onStartMinutes: (Int, Boolean) -> Unit,
    onStartAfterCurrent: (Boolean) -> Unit,
    onStartAfterTracks: (Int, Boolean) -> Unit,
    onToggleFade: (Boolean) -> Unit,
    onExtend: () -> Unit,
    onCancel: () -> Unit,
    showBack: Boolean = true,
) {
    val c = CloudyTheme.colors
    var customMinutes by remember { mutableStateOf("") }
    var trackCountText by remember { mutableStateOf("3") }

    if (showBack) SubPanelHeader("定时关闭", onBack = onBack)
    else Text("定时关闭", fontSize = 18.sp, fontWeight = FontWeight.Bold, color = c.inkPrimary)
    if (state.active) {
        // Measure the timer as a whole. Keep the actions together below it when
        // the current font would otherwise leave only a few digits on each line.
        FlowRow(
            modifier = Modifier
                .fillMaxWidth()
                .clip(RoundedCornerShape(CloudyCorners.Small))
                .background(c.accent.copy(alpha = 0.12f))
                .padding(horizontal = 12.dp, vertical = 10.dp),
            horizontalArrangement = Arrangement.SpaceBetween,
        ) {
            Text(
                state.summaryText, fontSize = 13.5.sp, fontWeight = FontWeight.SemiBold,
                color = c.accentInk, modifier = Modifier.align(Alignment.CenterVertically),
            )
            Row {
                if (state.mode == SleepTimerMode.DURATION) {
                    TextButton(onClick = onExtend, modifier = Modifier.heightIn(min = 48.dp)) {
                        Text("+${SleepTimerManager.EXTEND_MINUTES} 分钟", color = c.accentInk)
                    }
                }
                TextButton(onClick = onCancel, modifier = Modifier.heightIn(min = 48.dp)) {
                    Text("取消定时", color = c.accentInk)
                }
            }
        }
    }

    SleepTimerManager.PRESET_MINUTES.chunked(3).forEach { row ->
        Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
            row.forEach { mins ->
                Box(
                    modifier = Modifier.weight(1f).clip(CircleShape).background(c.hoverVeil)
                        .clickable { onStartMinutes(mins, state.fadeOutEnabled) }.heightIn(min = 48.dp),
                    contentAlignment = Alignment.Center,
                ) { Text("${mins} 分钟", fontSize = 14.sp, color = c.inkPrimary) }
            }
            repeat(3 - row.size) { Spacer(Modifier.weight(1f)) }
        }
    }

    Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(10.dp)) {
        CloudyTextField(
            value = customMinutes,
            onValueChange = { customMinutes = it.filter(Char::isDigit).take(3) },
            placeholder = "自定义分钟",
            keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Number),
            modifier = Modifier.weight(1f),
        )
        CloudyPrimaryButton(label = "开始", modifier = Modifier.heightIn(min = 48.dp), onClick = {
            customMinutes.toIntOrNull()?.takeIf { it > 0 }?.let { onStartMinutes(it, state.fadeOutEnabled) }
        })
    }

    Box(
        modifier = Modifier.fillMaxWidth().clip(RoundedCornerShape(CloudyCorners.Card))
            .background(if (state.mode == SleepTimerMode.AFTER_CURRENT_TRACK) c.accent.copy(alpha = 0.15f) else c.hoverVeil)
            .clickable { onStartAfterCurrent(state.fadeOutEnabled) }.heightIn(min = 48.dp)
            .padding(horizontal = 16.dp),
        contentAlignment = Alignment.CenterStart,
    ) { Text("播完当前歌曲后停止", fontSize = 14.sp, color = c.inkPrimary) }

    // Large type on a narrow screen moves the button to its own line instead of breaking the sentence.
    FlowRow(
        modifier = Modifier.fillMaxWidth(),
        horizontalArrangement = Arrangement.SpaceBetween,
        verticalArrangement = Arrangement.spacedBy(8.dp),
    ) {
        Row(
            modifier = Modifier.align(Alignment.CenterVertically),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(10.dp),
        ) {
            Text("再播", fontSize = 14.sp, color = c.inkPrimary)
            CloudyTextField(
                value = trackCountText,
                onValueChange = { trackCountText = it.filter(Char::isDigit).take(2) },
                placeholder = "首数",
                keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Number),
                modifier = Modifier.width(72.dp),
            )
            Text("首后停止", fontSize = 14.sp, color = c.inkPrimary)
        }
        CloudyPrimaryButton(label = "开始", modifier = Modifier.heightIn(min = 48.dp).align(Alignment.CenterVertically), onClick = {
            trackCountText.toIntOrNull()?.takeIf { it > 0 }?.let { onStartAfterTracks(it, state.fadeOutEnabled) }
        })
    }

    Row(
        modifier = Modifier.fillMaxWidth(),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.SpaceBetween,
    ) {
        Text("到时渐弱音量", fontSize = 14.sp, color = c.inkPrimary, modifier = Modifier.weight(1f))
        CloudySwitch(checked = state.fadeOutEnabled, onCheckedChange = onToggleFade)
    }
}

@OptIn(ExperimentalLayoutApi::class)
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

    FlowRow(
        modifier = Modifier.fillMaxWidth(),
        horizontalArrangement = Arrangement.SpaceBetween,
    ) {
        Text(
            text = "${"%.2f".format(speed)}×",
            fontSize = 22.sp,
            fontWeight = FontWeight.Bold,
            color = c.accentInk,
            modifier = Modifier.align(Alignment.CenterVertically),
        )
        TextButton(onClick = onReset, modifier = Modifier.heightIn(min = 48.dp)) {
            Text("恢复正常速度 (1.0×)", color = c.accentInk)
        }
    }

    CloudySlider(
        value = speed,
        onValueChange = { raw ->
            val snapped = (raw * 20f).roundToInt() / 20f
            onSetSpeed(snapped.coerceIn(0.5f, 2.0f), preservePitch)
        },
        valueRange = 0.5f..2.0f,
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
                    .selectable(selected, role = Role.RadioButton) { onSetSpeed(preset, preservePitch) }
                    .sizeIn(minWidth = 48.dp, minHeight = 48.dp).wrapContentHeight()
                    .padding(horizontal = 12.dp, vertical = 7.dp),
            ) {
                Text(
                    text = "${preset}×",
                    fontSize = 12.5.sp,
                    color = if (selected) c.accentOnSolid else c.inkPrimary,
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
        Text("保持音调不变", fontSize = 14.sp, color = c.inkPrimary, modifier = Modifier.weight(1f))
        CloudySwitch(checked = preservePitch, onCheckedChange = { onSetSpeed(speed, it) })
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun LyricsManagePanelContent(
    track: TrackItem,
    playback: PlaybackUiState,
    prefs: LyricsUserPrefs,
    onBack: () -> Unit,
    onBindLocal: () -> Unit,
    onUnbindLocal: () -> Unit,
    onOpenOffset: () -> Unit,
    onSetCentered: (Boolean) -> Unit,
    onSetFontScale: (Float) -> Unit,
    onSetDisplayMode: (LyricDisplayMode) -> Unit,
    onSetKaraokeStyle: (KaraokeStyle) -> Unit,
    onRefetch: () -> Unit,
    onCopy: () -> Unit,
    onUpdatePrefs: ((LyricsUserPrefs) -> LyricsUserPrefs) -> Unit,
    canBlur: Boolean,
    onPickVersion: () -> Unit,
    onPickStyle: () -> Unit,
    onExport: () -> Unit,
) {
    val c = CloudyTheme.colors
    val offsetMs = prefs.offsetFor(track.identityKey)
    val hasBound = prefs.boundLocalLyricsUri.containsKey(track.identityKey)

    SubPanelHeader("歌词管理", onBack = onBack)

    // Keep these four choices on the sheet's vertical scroll axis, even after
    // jumping back from the export actions. Wrap at large font sizes.
    Text("显示内容", fontSize = 13.sp, color = c.inkSecondary)
    FlowRow(
        modifier = Modifier.fillMaxWidth(),
        horizontalArrangement = Arrangement.spacedBy(8.dp),
        verticalArrangement = Arrangement.spacedBy(6.dp),
    ) {
        LyricDisplayMode.entries.forEach { mode ->
            val active = prefs.displayMode == mode
            Box(
                modifier = Modifier
                    .clip(CircleShape)
                    .background(if (active) c.accent else c.hoverVeil)
                    .selectable(active, role = Role.RadioButton) { onSetDisplayMode(mode) }
                    .sizeIn(minWidth = 48.dp, minHeight = 48.dp).wrapContentHeight()
                    .padding(horizontal = 12.dp, vertical = 7.dp),
            ) {
                Text(mode.label, fontSize = 12.5.sp, color = if (active) c.accentOnSolid else c.inkPrimary)
            }
        }
    }

    Row(
        modifier = Modifier.fillMaxWidth().heightIn(min = 48.dp).clickable(onClick = onPickStyle),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Text("歌词动效", fontSize = 13.5.sp, color = c.inkPrimary, modifier = Modifier.weight(1f))
        Text(LyricMotionStyle.fromStorage(prefs.motionStyle).label, fontSize = 13.5.sp, color = c.inkSecondary)
        Icon(CloudyIcons.ChevronRight, contentDescription = null, tint = c.inkMuted, modifier = Modifier.size(16.dp))
    }
    SwitchLine("整行亮起", prefs.wholeLine) { on -> onUpdatePrefs { it.copy(wholeLine = on) } }
    if (canBlur) {
        SwitchLine("模糊其余歌词", prefs.blurOthers) { on -> onUpdatePrefs { it.copy(blurOthers = on) } }
    } else {
        Text("模糊其余歌词需要 Android 12 以上，这台手机不支持。", fontSize = 12.5.sp, color = c.inkSecondary)
    }
    SwitchLine("隐藏作词作曲等制作信息", prefs.hideCredits) { on -> onUpdatePrefs { it.copy(hideCredits = on) } }
    LyricColorLine(prefs.color) { color -> onUpdatePrefs { it.copy(color = color) } }

    // 逐字动效: 关闭 / 小 / 中 / 大. 整行亮起 overrides it.
    if (!prefs.wholeLine) {
    Text("逐字动效", fontSize = 13.sp, color = c.inkSecondary)
    Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
        KaraokeStyle.entries.forEach { style ->
            val active = prefs.karaokeStyle == style
            Box(
                modifier = Modifier
                    .clip(CircleShape)
                    .background(if (active) c.accent else c.hoverVeil)
                    .selectable(active, role = Role.RadioButton) { onSetKaraokeStyle(style) }
                    .sizeIn(minWidth = 48.dp, minHeight = 48.dp).wrapContentHeight()
                    .padding(horizontal = 14.dp, vertical = 7.dp),
            ) {
                Text(style.label, fontSize = 12.5.sp, color = if (active) c.accentOnSolid else c.inkPrimary)
            }
        }
    }

    }

    Text("对齐", fontSize = 13.sp, color = c.inkSecondary)
    Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
        listOf(false to "靠左", true to "居中").forEach { (centered, label) ->
            val active = prefs.centered == centered
            Box(
                modifier = Modifier
                    .clip(CircleShape)
                    .background(if (active) c.accent else c.hoverVeil)
                    .selectable(active, role = Role.RadioButton) { onSetCentered(centered) }
                    .sizeIn(minWidth = 48.dp, minHeight = 48.dp).wrapContentHeight()
                    .padding(horizontal = 14.dp, vertical = 7.dp),
            ) {
                Text(label, fontSize = 12.5.sp, color = if (active) c.accentOnSolid else c.inkPrimary)
            }
        }
    }

    Row(
        modifier = Modifier.fillMaxWidth().heightIn(min = 48.dp).clickable(onClick = onOpenOffset),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Text("时间偏移", fontSize = 13.5.sp, color = c.inkPrimary, modifier = Modifier.weight(1f))
        Text("%+.1f 秒".format(offsetMs / 1000.0), fontSize = 13.5.sp, color = c.inkSecondary)
        Icon(CloudyIcons.ChevronRight, contentDescription = null, tint = c.inkMuted, modifier = Modifier.size(16.dp))
    }

    // Font scale
    Row(
        modifier = Modifier.fillMaxWidth(),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.SpaceBetween,
    ) {
        Text("歌词字号 (${(prefs.fontScale * 100).roundToInt()}%)", fontSize = 13.5.sp, color = c.inkPrimary)
    }
    CloudySlider(
        value = prefs.fontScale,
        onValueChange = { onSetFontScale(it.coerceIn(0.8f, 1.5f)) },
        valueRange = 0.8f..1.5f,
    )

    LinkLine("换一个版本…", onClick = onPickVersion)

    FlowRow(
        modifier = Modifier.fillMaxWidth(),
        horizontalArrangement = Arrangement.spacedBy(8.dp),
    ) {
        TextButton(onClick = onBindLocal) { Text("选择本地歌词", color = c.accentInk) }
        if (hasBound) {
            TextButton(onClick = onUnbindLocal) { Text("解除绑定", color = c.inkSecondary) }
        }
        TextButton(onClick = onRefetch, modifier = Modifier.heightIn(min = 48.dp)) { Text("重新匹配", color = c.accentInk) }
        if (playback.lyrics.isNotEmpty()) {
            TextButton(onClick = onExport, modifier = Modifier.heightIn(min = 48.dp)) { Text("导出为 .lrc", color = c.accentInk) }
        }
        TextButton(onClick = onCopy) {
            Icon(Icons.Rounded.ContentCopy, contentDescription = null, modifier = Modifier.size(16.dp), tint = c.inkPrimary)
            Spacer(Modifier.width(4.dp))
            Text("复制", color = c.inkPrimary)
        }
    }
}

/** 桌面悬浮歌词 (moved here from 设置): one switch, then compact chip rows once it is on. */
@Composable
internal fun FloatingLyricsSection(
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
        Text("桌面悬浮歌词", fontSize = 14.sp, color = c.inkPrimary, modifier = Modifier.weight(1f))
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
                    Text(label, fontSize = 12.sp, color = if (active) c.accentOnSolid else c.inkPrimary)
                }
            }
        }
    }
}
