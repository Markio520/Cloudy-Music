package com.markio520.cloudymusic.ui.player

import com.markio520.cloudymusic.ui.components.DesktopSegmentedControl
import com.markio520.cloudymusic.ui.components.SheetCard
import com.markio520.cloudymusic.ui.components.GroupRow
import com.markio520.cloudymusic.ui.components.PlainIconButton
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.IntrinsicSize
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.platform.LocalConfiguration
import com.markio520.cloudymusic.ui.components.CloudyTextField
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import com.markio520.cloudymusic.ui.components.CloudySlider
import com.markio520.cloudymusic.ui.components.CloudySheet
import com.markio520.cloudymusic.ui.components.CloudyIcons
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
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
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.selection.selectable
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.Icon
import androidx.compose.material3.LocalTextStyle
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import kotlinx.coroutines.flow.StateFlow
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

private enum class LyricsTab(val label: String) { SONG("本曲"), DISPLAY("显示"), DESKTOP("桌面歌词") }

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
    PlayMode.SEQUENTIAL -> CloudyIcons.ArrowRight
    PlayMode.REPEAT_ALL -> com.markio520.cloudymusic.ui.components.CloudyIcons.Repeat
    PlayMode.REPEAT_ONE -> CloudyIcons.RepeatOne
    PlayMode.SHUFFLE -> com.markio520.cloudymusic.ui.components.CloudyIcons.Shuffle
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun PlayerMoreBottomSheet(
    track: TrackItem,
    playback: PlaybackUiState,
    sleepTimer: SleepTimerState = SleepTimerState(),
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
    onFmReduceArtist: (() -> Unit)? = null,
    sleepTimerFlow: StateFlow<SleepTimerState>? = null,
) {
    val activeSleepTimer = sleepTimerFlow?.collectAsStateWithLifecycle()?.value ?: sleepTimer
    val c = CloudyTheme.colors
    val context = androidx.compose.ui.platform.LocalContext.current
    // A whole file that is this song: not an online stream, and not one track cut out of an album file.
    val hasAudioFile = track.startMs == 0L && track.endMs == 0L &&
        (isDownloaded || SystemShareAndShortcuts.canShareAudioFile(track))
    val motionStyle = LyricMotionStyle.fromStorage(lyricsPrefs.motionStyle)
    var panel by remember(track.identityKey, initialPanel) { mutableStateOf(initialPanel) }
    // Kept here so that coming back from 歌词版本 or 歌词动效 shows the same tab.
    var lyricsTab by remember(track.identityKey) {
        mutableStateOf(if (playback.lyrics.isEmpty()) LyricsTab.SONG else LyricsTab.DISPLAY)
    }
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
                .verticalScroll(androidx.compose.runtime.key(panel) { rememberScrollState() })
                .padding(horizontal = if (menu) 0.dp else 20.dp, vertical = if (menu) 0.dp else 6.dp),
            verticalArrangement = Arrangement.spacedBy(if (menu) 0.dp else 12.dp),
        ) {
            when (panel) {
                PlayerMoreSubPanel.MENU -> {
                    // Song with ⓘ · one row of actions · volume · two-column settings · file actions.
                    fun go(open: (TrackItem) -> Unit) {
                        onDismiss()
                        open(track)
                    }
                    Row(Modifier.padding(start = 20.dp, end = 8.dp, top = 14.dp, bottom = 4.dp), verticalAlignment = Alignment.CenterVertically) {
                        Box(
                            modifier = Modifier
                                .size(48.dp)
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
                                Icon(CloudyIcons.Note, null, tint = c.inkMuted, modifier = Modifier.size(20.dp))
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
                        PlainIconButton(CloudyIcons.Info, "歌曲信息", { go(onShowDetails) }, tint = c.inkSecondary)
                    }
                    // Narrow with large text: the actions wrap three to a row.
                    val tight = LocalConfiguration.current.screenWidthDp < 270 * LocalDensity.current.fontScale
                    val actions: List<Triple<ImageVector, String, () -> Unit>> = listOfNotNull(
                        if (track.artist.isNotBlank()) Triple(CloudyIcons.Mine, "歌手", { go(onOpenArtist) }) else null,
                        if (track.album.isNotBlank()) Triple(CloudyIcons.Disc, "专辑", { go(onOpenAlbum) }) else null,
                        Triple(if (isDownloaded) CloudyIcons.CheckCircle else CloudyIcons.Download, if (isDownloaded) "已下载" else "下载", {
                            onDownloadTrack()
                            onDismiss()
                        }),
                        Triple(CloudyIcons.Wave, "音效", {
                            onDismiss()
                            onOpenAudioEffects()
                        }),
                        Triple(CloudyIcons.Timer, if (activeSleepTimer.active) activeSleepTimer.summaryText else "定时关闭", {
                            panel = PlayerMoreSubPanel.SLEEP_TIMER
                        }),
                        Triple(CloudyIcons.Share, "分享…", {
                            onDismiss()
                            onShareTrack()
                        }),
                    )
                    val perRow = if (tight) 3 else actions.size
                    Column(
                        Modifier.fillMaxWidth().padding(start = 12.dp, end = 12.dp, top = 10.dp, bottom = 4.dp),
                        verticalArrangement = Arrangement.spacedBy(10.dp),
                    ) {
                        actions.chunked(perRow).forEach { row ->
                            Row(Modifier.fillMaxWidth()) {
                                row.forEach { (icon, label, run) ->
                                    QuickTile(icon, label, Modifier.weight(1f), onClick = run)
                                }
                                repeat(perRow - row.size) { Spacer(Modifier.weight(1f)) }
                            }
                        }
                    }
                    if (onFmReduceArtist != null) {
                        SongChip(
                            CloudyIcons.Dislike, "少推这位歌手",
                            Modifier.fillMaxWidth().padding(start = 16.dp, end = 16.dp, top = 6.dp, bottom = 4.dp),
                        ) {
                            onDismiss()
                            onFmReduceArtist()
                        }
                    }
                    SystemVolumeRow()
                    val speed = "${"%.2f".format(playback.playbackSpeed).trimEnd('0').trimEnd('.')}×"
                    val lyricsSummary = if (motionStyle != LyricMotionStyle.CLASSIC) motionStyle.label
                    else if (lyricsPrefs.wholeLine) "整行亮起"
                    else if (lyricsPrefs.karaokeStyle == KaraokeStyle.OFF) lyricsPrefs.displayMode.label
                    else "逐字动效 · ${lyricsPrefs.karaokeStyle.label}"
                    val settings: List<Triple<String, String, () -> Unit>> = listOfNotNull(
                        Triple("播放器样式", stageStyle.label, { panel = PlayerMoreSubPanel.STAGE_STYLE }),
                        onOpenScenePicker?.let { open ->
                            Triple("换场景", sceneName, {
                                onDismiss()
                                open()
                            })
                        },
                        Triple("音质", audioQuality.label, { panel = PlayerMoreSubPanel.QUALITY }),
                        Triple("倍速", speed, { panel = PlayerMoreSubPanel.SPEED }),
                        Triple("歌词", lyricsSummary, { panel = PlayerMoreSubPanel.LYRICS }),
                        onOpenOutputSwitcher?.let { open ->
                            Triple("输出设备", "选择…", {
                                onDismiss()
                                open()
                            })
                        },
                    )
                    Column(
                        Modifier.fillMaxWidth().padding(start = 16.dp, end = 16.dp, top = 6.dp),
                        verticalArrangement = Arrangement.spacedBy(8.dp),
                    ) {
                        settings.chunked(2).forEach { row ->
                            Row(
                                Modifier.fillMaxWidth().height(IntrinsicSize.Max),
                                horizontalArrangement = Arrangement.spacedBy(8.dp),
                            ) {
                                row.forEach { (title, value, open) ->
                                    SettingCard(title, value, Modifier.weight(1f).fillMaxHeight(), open)
                                }
                                if (row.size == 1) Spacer(Modifier.weight(1f))
                            }
                        }
                    }
                    if (hasAudioFile) {
                        SheetCard(
                            listOfNotNull<@Composable () -> Unit>(
                                if (Ringtones.supported) {
                                    { GroupRow("设为铃声", onClick = { panel = PlayerMoreSubPanel.RINGTONE }) }
                                } else null,
                                {
                                    GroupRow("分享音频文件", onClick = {
                                        onDismiss()
                                        onShareAudio(track)
                                    })
                                },
                            ),
                            Modifier.padding(start = 16.dp, end = 16.dp, top = 12.dp),
                        )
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
                        state = activeSleepTimer,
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
                        tab = lyricsTab,
                        onSelectTab = { lyricsTab = it },
                        floating = {
                            FloatingLyricsSection(
                                config = floatingLyrics,
                                hasOverlayPermission = hasOverlayPermission,
                                onUpdate = onUpdateFloatingLyrics,
                                onRequestPermission = onRequestOverlayPermission,
                            )
                        },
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
                }
            }
            Spacer(Modifier.height(if (menu) 18.dp else 10.dp))
        }
    }
}

@Composable
private fun QuickTile(icon: ImageVector, label: String, modifier: Modifier = Modifier, onClick: () -> Unit) {
    val c = CloudyTheme.colors
    Column(
        modifier = modifier
            .clip(RoundedCornerShape(12.dp))
            .clickable(onClick = onClick),
        horizontalAlignment = Alignment.CenterHorizontally,
    ) {
        Box(
            modifier = Modifier
                .size(48.dp)
                .clip(RoundedCornerShape(15.dp))
                .background(if (c.isDark) Color.White.copy(alpha = 0.08f) else Color.Black.copy(alpha = 0.05f)),
            contentAlignment = Alignment.Center,
        ) {
            Icon(icon, contentDescription = null, tint = c.inkPrimary, modifier = Modifier.size(20.dp))
        }
        Spacer(Modifier.height(6.dp))
        Text(label, fontSize = 11.5.sp, color = c.inkSecondary, maxLines = 2, overflow = TextOverflow.Ellipsis,
            textAlign = androidx.compose.ui.text.style.TextAlign.Center)
    }
}

/** One setting of the song: its name over the current choice. */
@Composable
private fun SettingCard(title: String, value: String, modifier: Modifier = Modifier, onClick: () -> Unit) {
    val c = CloudyTheme.colors
    val shape = RoundedCornerShape(CloudyCorners.Card)
    Column(
        modifier = modifier
            .clip(shape)
            .background(c.surfaceElevated)
            .border(1.dp, c.hairline, shape)
            .clickable(onClick = onClick)
            .heightIn(min = 52.dp)
            .padding(horizontal = 12.dp, vertical = 8.dp),
        verticalArrangement = Arrangement.Center,
    ) {
        Text(title, fontSize = 11.5.sp, color = c.inkSecondary)
        Text(value, fontSize = 14.sp, fontWeight = FontWeight.SemiBold, color = c.inkPrimary, maxLines = 2, overflow = TextOverflow.Ellipsis)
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
        Icon(CloudyIcons.Volume, contentDescription = null, tint = c.inkSecondary, modifier = Modifier.size(18.dp))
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

/** Back arrow and title, the same on every sub-panel. */
@Composable
internal fun SubPanelHeader(title: String, onBack: () -> Unit) {
    Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically) {
        PlainIconButton(CloudyIcons.Back, "返回", onBack, Modifier.offset(x = (-12).dp), iconSize = 20.dp)
        Text(title, fontSize = 18.sp, fontWeight = FontWeight.Bold, color = CloudyTheme.colors.inkPrimary,
            modifier = Modifier.offset(x = (-8).dp))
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
                style = LocalTextStyle.current.copy(fontFeatureSettings = "tnum"),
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

    SheetCard(
        listOf(
            {
                Box(
                    modifier = Modifier.fillMaxWidth()
                        .background(if (state.mode == SleepTimerMode.AFTER_CURRENT_TRACK) c.accentSoft else Color.Transparent)
                        .clickable { onStartAfterCurrent(state.fadeOutEnabled) }.heightIn(min = 52.dp)
                        .padding(horizontal = 16.dp),
                    contentAlignment = Alignment.CenterStart,
                ) { Text("播完当前歌曲后停止", fontSize = 15.sp, color = c.inkPrimary) }
            },
            {
                SleepInputRow("再播几首后停止", trackCountText, "首数", "首数", { trackCountText = it.filter(Char::isDigit).take(2) }) {
                    trackCountText.toIntOrNull()?.takeIf { it > 0 }?.let { onStartAfterTracks(it, state.fadeOutEnabled) }
                }
            },
            {
                SleepInputRow("自定义分钟", customMinutes, "分钟", "自定义分钟", { customMinutes = it.filter(Char::isDigit).take(3) }) {
                    customMinutes.toIntOrNull()?.takeIf { it > 0 }?.let { onStartMinutes(it, state.fadeOutEnabled) }
                }
            },
            {
                Row(
                    modifier = Modifier.fillMaxWidth().heightIn(min = 52.dp).padding(horizontal = 16.dp),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    Text("到时渐弱音量", fontSize = 15.sp, color = c.inkPrimary, modifier = Modifier.weight(1f))
                    CloudySwitch(checked = state.fadeOutEnabled, onCheckedChange = onToggleFade)
                }
            },
        ),
    )
}

/** A name, a short number field and 开始; large type moves the field and button to their own line. */
@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun SleepInputRow(
    title: String,
    value: String,
    placeholder: String,
    label: String,
    onValueChange: (String) -> Unit,
    onStart: () -> Unit,
) {
    val c = CloudyTheme.colors
    FlowRow(
        modifier = Modifier.fillMaxWidth().padding(start = 16.dp, end = 4.dp, top = 4.dp, bottom = 4.dp),
        horizontalArrangement = Arrangement.SpaceBetween,
    ) {
        Text(title, fontSize = 15.sp, color = c.inkPrimary, modifier = Modifier.align(Alignment.CenterVertically))
        Row(Modifier.align(Alignment.CenterVertically), verticalAlignment = Alignment.CenterVertically) {
            CloudyTextField(
                value = value,
                onValueChange = onValueChange,
                placeholder = placeholder,
                label = label,
                keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Number),
                modifier = Modifier.width(88.dp),
            )
            TextButton(onClick = onStart, modifier = Modifier.heightIn(min = 48.dp)) {
                Text("开始", color = c.accentInk, fontWeight = FontWeight.SemiBold)
            }
        }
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
            Text("恢复 1.0×", color = c.accentInk)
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

    // Two rows, so that every preset is on screen.
    BoxWithConstraints(Modifier.fillMaxWidth()) {
        val perRow = if (maxWidth < 256.dp * LocalDensity.current.fontScale) 3 else 4
        Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
            PlaybackController.SPEED_PRESETS.toList().chunked(perRow).forEach { row ->
                Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                    row.forEach { preset ->
                        val selected = kotlin.math.abs(speed - preset) < 0.02f
                        Box(
                            modifier = Modifier
                                .weight(1f)
                                .clip(CircleShape)
                                .background(if (selected) c.accent else c.hoverVeil)
                                .selectable(selected, role = Role.RadioButton) { onSetSpeed(preset, preservePitch) }
                                .heightIn(min = 48.dp),
                            contentAlignment = Alignment.Center,
                        ) {
                            Text(
                                text = "${preset}×",
                                fontSize = 12.5.sp,
                                color = if (selected) c.accentOnSolid else c.inkPrimary,
                                fontWeight = if (selected) FontWeight.Bold else FontWeight.Normal,
                            )
                        }
                    }
                    repeat(perRow - row.size) { Spacer(Modifier.weight(1f)) }
                }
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
    tab: LyricsTab,
    onSelectTab: (LyricsTab) -> Unit,
    /** The 桌面歌词 tab. */
    floating: @Composable () -> Unit,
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

    SubPanelHeader("歌词", onBack = onBack)
    DesktopSegmentedControl(
        items = LyricsTab.entries.map { it to it.label },
        selected = tab,
        onSelect = onSelectTab,
        fill = true,
        minHeight = 54.dp,
    )

    val hasLyrics = playback.lyrics.isNotEmpty()
    when (tab) {
        LyricsTab.SONG -> {
            SheetCard(
                listOfNotNull<@Composable () -> Unit>(
                    { LinkLine(if (hasLyrics) "换一个版本…" else "搜索歌词", inCard = true, onClick = onPickVersion) },
                    { LinkLine("导入本地歌词", inCard = true, onClick = onBindLocal) },
                    { LinkLine("重新匹配", inCard = true, onClick = onRefetch) },
                    if (hasBound) {
                        { LinkLine("解除绑定", inCard = true, onClick = onUnbindLocal) }
                    } else null,
                ),
            )
            SheetCard(
                listOf { GroupRow("时间偏移", value = "%+.1f 秒".format(offsetMs / 1000.0), onClick = onOpenOffset) },
            )
            if (hasLyrics) {
                SheetCard(
                    listOf(
                        { GroupRow("导出为 .lrc", onClick = onExport, chevron = false) },
                        { GroupRow("复制歌词", onClick = onCopy, chevron = false) },
                    ),
                )
            }
        }
        LyricsTab.DISPLAY -> {
            SheetCard(
                listOf(
                    {
                        Column {
                            DesktopSegmentedControl(
                                items = LyricDisplayMode.entries.map { it to it.label },
                                selected = prefs.displayMode,
                                onSelect = onSetDisplayMode,
                                fill = true,
                                minHeight = 54.dp,
                                modifier = Modifier.padding(start = 12.dp, end = 12.dp, top = 10.dp),
                            )
                            GroupRow("歌词动效", value = LyricMotionStyle.fromStorage(prefs.motionStyle).label, onClick = onPickStyle)
                        }
                    },
                    {
                        SwitchLine("整行亮起", prefs.wholeLine, Modifier.padding(horizontal = 16.dp)) { on ->
                            onUpdatePrefs { it.copy(wholeLine = on) }
                        }
                    },
                    {
                        if (canBlur) {
                            SwitchLine("模糊其余歌词", prefs.blurOthers, Modifier.padding(horizontal = 16.dp)) { on ->
                                onUpdatePrefs { it.copy(blurOthers = on) }
                            }
                        } else {
                            Text("模糊其余歌词需要 Android 12 以上。", fontSize = 12.5.sp, color = c.inkSecondary,
                                modifier = Modifier.padding(16.dp))
                        }
                    },
                    {
                        SwitchLine("隐藏制作信息", prefs.hideCredits, Modifier.padding(horizontal = 16.dp)) { on ->
                            onUpdatePrefs { it.copy(hideCredits = on) }
                        }
                    },
                ),
            )
            val scale = "${(prefs.fontScale * 100).roundToInt()}%"
            SheetCard(
                listOfNotNull<@Composable () -> Unit>(
                    if (!prefs.wholeLine) {
                        {
                            SegmentLine("逐字动效", KaraokeStyle.entries.map { it to it.label }, prefs.karaokeStyle, onSetKaraokeStyle)
                        }
                    } else null,
                    { SegmentLine("对齐", listOf(false to "靠左", true to "居中"), prefs.centered, onSetCentered) },
                    {
                        Row(Modifier.padding(horizontal = 16.dp).heightIn(min = 52.dp), verticalAlignment = Alignment.CenterVertically) {
                            Text("字号", fontSize = 15.sp, color = c.inkPrimary)
                            CloudySlider(
                                value = prefs.fontScale,
                                onValueChange = { onSetFontScale(it.coerceIn(0.8f, 1.5f)) },
                                valueRange = 0.8f..1.5f,
                                modifier = Modifier.weight(1f).padding(horizontal = 12.dp),
                            )
                            Text(scale, fontSize = 14.sp, color = c.inkSecondary)
                        }
                    },
                    {
                        LyricColorLine(prefs.color, Modifier.padding(horizontal = 16.dp)) { color ->
                            onUpdatePrefs { it.copy(color = color) }
                        }
                    },
                ),
            )
        }
        LyricsTab.DESKTOP -> floating()
    }
}

/** A name and its choices; large type or a narrow screen puts the choices on their own line. */
@Composable
private fun <T> SegmentLine(title: String, items: List<Pair<T, String>>, selected: T, choose: (T) -> Unit) {
    val c = CloudyTheme.colors
    BoxWithConstraints(Modifier.fillMaxWidth().padding(horizontal = 16.dp, vertical = 6.dp)) {
        val scale = LocalDensity.current.fontScale
        val width = 48.dp * scale * items.size
        val beside = maxWidth >= width + 80.dp * scale
        val name: @Composable () -> Unit = { Text(title, fontSize = 15.sp, color = c.inkPrimary) }
        val control: @Composable (Modifier) -> Unit = {
            DesktopSegmentedControl(items = items, selected = selected, onSelect = choose, fill = true, minHeight = 54.dp, modifier = it)
        }
        if (beside) {
            Row(Modifier.heightIn(min = 40.dp), verticalAlignment = Alignment.CenterVertically) {
                Box(Modifier.weight(1f)) { name() }
                control(Modifier.width(width))
            }
        } else {
            Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
                name()
                control(Modifier)
            }
        }
    }
}

/** 桌面悬浮歌词 (moved here from 设置): one switch, then its options once it is on. */
@Composable
internal fun FloatingLyricsSection(
    config: FloatingLyricsConfig,
    hasOverlayPermission: Boolean,
    onUpdate: (FloatingLyricsConfig) -> Unit,
    onRequestPermission: () -> Unit,
) {
    val on = config.enabled && hasOverlayPermission
    val inset = Modifier.padding(horizontal = 16.dp)
    val switches: List<@Composable () -> Unit> = listOf(
        {
            SwitchLine("桌面悬浮歌词", on, inset) { want ->
                if (want && !hasOverlayPermission) onRequestPermission() else onUpdate(config.copy(enabled = want))
            }
        },
        { SwitchLine("双行", config.twoLines, inset) { onUpdate(config.copy(twoLines = it)) } },
        { SwitchLine("优先翻译", config.showTranslation, inset) { onUpdate(config.copy(showTranslation = it)) } },
        { SwitchLine("暂停时隐藏", config.hideWhenPaused, inset) { onUpdate(config.copy(hideWhenPaused = it)) } },
        { SwitchLine("锁定位置（防误触）", config.locked, inset) { onUpdate(config.copy(locked = it)) } },
    )
    SheetCard(if (on) switches else switches.take(1))
    if (!on) return
    val sizes = listOf(14f to "小", 16f to "标准", 19f to "大", 22f to "特大")
    val alphas = listOf(0.55f to "55%", 0.75f to "75%", 0.88f to "88%", 1.0f to "100%")
    val colors = listOf("#FFFFFF" to "白色", "#89EBCB" to "薄荷", "#FFDB88" to "暖黄", "#FFABCC" to "粉色")
    SheetCard(
        listOf(
            {
                SegmentLine("字号", sizes, sizes.minBy { abs(it.first - config.fontSizeSp) }.first) {
                    onUpdate(config.copy(fontSizeSp = it))
                }
            },
            {
                SegmentLine("不透明度", alphas, alphas.minBy { abs(it.first - config.alpha) }.first) {
                    onUpdate(config.copy(alpha = it))
                }
            },
            { SegmentLine("颜色", colors, config.textColorHex) { onUpdate(config.copy(textColorHex = it)) } },
        ),
    )
}
