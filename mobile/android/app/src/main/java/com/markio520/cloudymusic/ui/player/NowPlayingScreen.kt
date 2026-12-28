package com.markio520.cloudymusic.ui.player

import com.markio520.cloudymusic.ui.icons.rounded.Person
import androidx.compose.animation.AnimatedContent
import androidx.compose.animation.animateColorAsState
import androidx.compose.animation.core.Animatable
import androidx.compose.animation.core.FastOutSlowInEasing
import androidx.compose.animation.core.animateFloatAsState
import androidx.compose.animation.core.spring
import androidx.compose.animation.core.tween
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.animation.togetherWith
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.ExperimentalFoundationApi
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.combinedClickable
import androidx.compose.foundation.gestures.detectHorizontalDragGestures
import androidx.compose.foundation.gestures.detectTapGestures
import androidx.compose.foundation.gestures.detectVerticalDragGestures
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.semantics.LiveRegionMode
import androidx.compose.ui.semantics.liveRegion
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.semantics.clearAndSetSemantics
import androidx.compose.runtime.key
import com.markio520.cloudymusic.ui.components.rememberMissingCover
import com.markio520.cloudymusic.ui.components.sceneMask
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.layout.wrapContentHeight
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import com.markio520.cloudymusic.ui.icons.Icons
import com.markio520.cloudymusic.ui.icons.rounded.DownloadDone
import com.markio520.cloudymusic.ui.icons.rounded.MusicNote
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.State
import androidx.compose.runtime.derivedStateOf
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableFloatStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.runtime.mutableLongStateOf
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.BlurredEdgeTreatment
import androidx.compose.ui.draw.alpha
import androidx.compose.ui.draw.blur
import androidx.compose.foundation.interaction.collectIsDraggedAsState
import androidx.compose.ui.draw.clip
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.Shadow
import androidx.compose.ui.graphics.StrokeCap
import androidx.compose.ui.graphics.TransformOrigin
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.graphics.lerp
import androidx.compose.ui.hapticfeedback.HapticFeedbackType
import androidx.compose.ui.input.pointer.pointerInput
import com.markio520.cloudymusic.ui.components.Motion
import com.markio520.cloudymusic.ui.components.LocalReduceMotion
import com.markio520.cloudymusic.ui.components.stillDecor
import com.markio520.cloudymusic.ui.components.heartBounce
import androidx.compose.ui.input.pointer.util.VelocityTracker
import androidx.compose.animation.core.Spring
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.platform.LocalClipboardManager
import androidx.compose.ui.platform.LocalHapticFeedback
import androidx.compose.ui.platform.LocalView
import androidx.compose.ui.text.AnnotatedString
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.ui.draw.drawBehind
import androidx.compose.ui.text.TextLayoutResult
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.TextUnit
import com.markio520.cloudymusic.ui.components.CloudyIcons
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.IntOffset
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import coil.compose.AsyncImage
import com.markio520.cloudymusic.core.LyricLine
import com.markio520.cloudymusic.model.KaraokeStyle
import com.markio520.cloudymusic.model.LyricDisplayMode
import com.markio520.cloudymusic.model.PlayerStageStyle
import com.markio520.cloudymusic.model.TrackItem
import com.markio520.cloudymusic.model.lyricIndexAt
import com.markio520.cloudymusic.playback.PlaybackUiState
import com.markio520.cloudymusic.ui.components.CloudyMenuItem
import com.markio520.cloudymusic.ui.components.CloudyMenuSheet
import com.markio520.cloudymusic.ui.components.CloudyScrubBar
import com.markio520.cloudymusic.ui.components.sideInsets
import com.markio520.cloudymusic.ui.theme.AmbientPalette
import com.markio520.cloudymusic.ui.theme.CloudyCorners
import com.markio520.cloudymusic.ui.theme.CloudyTheme
import kotlin.math.roundToInt
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch

/** White lyric ink on scenes: soft wide shadow plus a tight one (mock: 0 2 16 .45, 0 1 3 .3). */
private val LyricShadow = Shadow(Color(0x73000000), Offset(0f, 4f), 22f)
private val TitleShadow = Shadow(Color(0x4D000000), Offset(0f, 2f), 12f)

/** 09 full lyrics: extra veil on top of the 08 player gradient to reach .55 / .45 / .40 / .50 / .65. */
private val FullLyricsVeil = Brush.verticalGradient(
    0f to Color.Black.copy(alpha = 0.22f),
    0.37f to Color.Black.copy(alpha = 0.37f),
    0.55f to Color.Black.copy(alpha = 0.40f),
    0.85f to Color.Transparent,
    1f to Color.Transparent,
)

/**
 * Now Playing (08 / 08b / 09 / 12).
 * - 沉浸场景: full-screen scene, big current lyric + next line at the upper left, compact bottom rows.
 * - Tap an empty area to hide ⌄ / ⋯ and the bottom controls (title and artist stay); tap again to restore.
 * - Tap the lyric to open the full lyric list over a darker scene; tap a line to seek, empty area to return.
 * - 私人 FM uses the same layout with 不喜欢 / 下载 in the bottom row; the song before is a swipe to the right.
 * - 黑胶 and 流光 keep their stages and share the same top bar and bottom rows.
 */
@OptIn(ExperimentalFoundationApi::class)
@Composable
fun NowPlayingScreen(
    /** Without its position, which moves all the time: see [position]. */
    playback: PlaybackUiState,
    position: () -> Long,
    isFavorite: Boolean,
    defaultStage: PlayerStageStyle,
    swipeToSkip: Boolean,
    ambient: AmbientPalette,
    onQueueChange: (Boolean) -> Unit,
    onDismiss: () -> Unit,
    onCycleStageStyle: () -> Unit,
    onTogglePlay: () -> Unit,
    onNext: () -> Unit,
    onPrevious: (bySwipe: Boolean) -> Unit,
    onSeek: (Long) -> Unit,
    onCyclePlayMode: () -> Unit,
    onToggleFavorite: (TrackItem) -> Unit,
    onAddToPlaylist: (TrackItem) -> Unit,
    lyricsPrefs: com.markio520.cloudymusic.model.LyricsUserPrefs = com.markio520.cloudymusic.model.LyricsUserPrefs(),
    onOpenMore: (PlayerMoreSubPanel) -> Unit = {},
    onRetryPlayback: () -> Unit = {},
    onDismissError: () -> Unit = {},
    sceneSource: com.markio520.cloudymusic.data.scene.SceneSource? = null,
    sceneDynamic: Boolean = false,
    isPrivateFm: Boolean = false,
    isDownloaded: Boolean = false,
    onDownload: (TrackItem) -> Unit = {},
    onFmDislike: (TrackItem) -> Unit = {},
    /** FM: long-press 不喜欢 → 少推这位歌手 (moved here from the old home FM capsule). */
    onFmReduceArtist: (TrackItem) -> Unit = {},
    onOpenAlbum: (TrackItem) -> Unit = {},
    onOpenArtist: (TrackItem) -> Unit = {},
    onShowDetails: (TrackItem) -> Unit = {},
    onLyricMessage: (String) -> Unit = {},
    /** 时间偏移 as a small bar over the controls, so the lyrics stay in view. */
    offsetBar: Boolean = false,
    onAdjustOffset: (Long) -> Unit = {},
    onCloseOffsetBar: () -> Unit = {},
    /** Drag-down offset, shared with [PlayerExpandHost] which draws it and animates the close. */
    dragState: PlayerDragState = remember { PlayerDragState() },
) {
    val track = playback.currentTrack ?: return
    // Lyrics open: 沉浸场景 shows the full list over the scene (09); 黑胶 temporarily switches to 流光.
    var lyricsOpen by remember(defaultStage) { mutableStateOf(false) }
    var controlsHidden by remember { mutableStateOf(false) }
    val sceneStage = defaultStage == PlayerStageStyle.SCENE
    val stageStyle = if (lyricsOpen && !sceneStage) PlayerStageStyle.LYRICS else defaultStage
    val short = androidx.compose.ui.platform.LocalConfiguration.current.screenHeightDp < 460
    LaunchedEffect(offsetBar) {
        if (offsetBar) {
            controlsHidden = false
            lyricsOpen = true
        }
    }
    androidx.activity.compose.BackHandler(enabled = lyricsOpen || controlsHidden || offsetBar) {
        when {
            offsetBar -> onCloseOffsetBar()
            controlsHidden -> controlsHidden = false
            else -> lyricsOpen = false
        }
    }
    KeepScreenOn(showing = lyricsOpen || stageStyle == PlayerStageStyle.LYRICS, playing = playback.isPlaying)
    var cardFrom by remember(track.identityKey) { mutableStateOf<Int?>(null) }
    val c = CloudyTheme.colors
    val haptics = LocalHapticFeedback.current
    val scope = rememberCoroutineScope()

    var isScrubbing by remember(track.identityKey) { mutableStateOf(false) }
    var scrubPosition by remember(track.identityKey) { mutableFloatStateOf(0f) }

    val dragOffsetY = dragState.offset
    val dragOffsetX = remember(track.identityKey, lyricsOpen, swipeToSkip) { Animatable(0f) }
    val reduce = LocalReduceMotion.current
    val quiet = stillDecor()
    val nextSong by rememberUpdatedState(onNext)
    val previousSong by rememberUpdatedState(onPrevious)
    val dismiss by rememberUpdatedState(onDismiss)
    val snapBack by rememberUpdatedState(reduce)

    val blend = if (quiet) 0 else 650
    val animatedPrimary by animateColorAsState(ambient.primaryGlow, tween(blend), label = "glow1")
    val animatedSecondary by animateColorAsState(ambient.secondaryGlow, tween(blend), label = "glow2")
    val animatedBase by animateColorAsState(ambient.deepBase, tween(blend), label = "glowBase")
    val smoothAmbient = AmbientPalette(animatedPrimary, animatedSecondary, animatedBase, ambient.accentLight, ambient.accentDark)

    val lines = remember(playback.lyrics, lyricsPrefs.hideCredits) {
        if (lyricsPrefs.hideCredits) com.markio520.cloudymusic.model.withoutCredits(playback.lyrics) else playback.lyrics
    }
    val plain = playback.lyricsPlain
    val offset = lyricsPrefs.offsetFor(track.identityKey)
    // Lyrics without times have nothing to move by: they show as in 经典, which goes on as it was.
    val motion = com.markio520.cloudymusic.model.LyricMotionConfig.resolve(
        lyricsPrefs.motionStyle, lyricsPrefs.karaokeStyle, lyricsPrefs.wholeLine, reduce,
        calm = com.markio520.cloudymusic.ui.components.LocalCalmMotion.current,
    ).takeIf { it.style != com.markio520.cloudymusic.model.LyricMotionStyle.CLASSIC && !plain && lines.isNotEmpty() }
        ?.let { LyricMotionSource(it, playback.isPlaying, playback.playbackSpeed) { position() + offset } }
    val smoothLyricPos = if (plain || lines.isEmpty() || motion != null) {
        remember { mutableLongStateOf(0L) }
    } else key(track.identityKey) {
        rememberSmoothLyricPosition(
            { com.markio520.cloudymusic.model.effectiveLyricPositionMs(position(), offset) },
            playback.isPlaying && !quiet,
            playback.playbackSpeed,
        )
    }
    val activeLyricIndex = if (motion != null) {
        val now by rememberUpdatedState(motion.position)
        remember(lines) { derivedStateOf { lyricIndexAt(lines, now()) } }
    } else remember(lines, smoothLyricPos, plain) {
        derivedStateOf { if (plain) -1 else lyricIndexAt(lines, smoothLyricPos.value) }
    }
    val seekLyric: ((Long) -> Unit)? = if (plain) null else { time -> onSeek((time - offset).coerceAtLeast(0L)) }
    // 整行亮起 lights the line at once: no word-by-word animation or sweep.
    val karaoke = if (lyricsPrefs.wholeLine || quiet) KaraokeStyle.OFF else lyricsPrefs.karaokeStyle
    val lyricInk = Color(lyricsPrefs.color.argb)
    val context = androidx.compose.ui.platform.LocalContext.current
    // Lyrics without times have no current line to keep sharp.
    val blurOthers = lyricsPrefs.blurOthers && !playback.lyricsPlain &&
        remember { com.markio520.cloudymusic.ui.components.supportsRenderEffectBlur(context) }

    val effectiveDuration = playback.durationMs.coerceAtLeast(track.durationMs).coerceAtLeast(1L)
    val sliderFraction = {
        if (isScrubbing) scrubPosition else (position().toFloat() / effectiveDuration).coerceIn(0f, 1f)
    }
    val chromeAlpha by animateFloatAsState(if (controlsHidden) 0f else 1f, Motion.tween(if (reduce) 0 else Motion.MEDIUM), label = "chrome")
    // 双行接唱 reaches further down the open stage than the shade meant for one line.
    val veiled = lyricsOpen || motion?.config?.style == com.markio520.cloudymusic.model.LyricMotionStyle.PAIR
    val veilAlpha by animateFloatAsState(if (sceneStage && veiled) 1f else 0f, Motion.tween(if (reduce) 0 else Motion.LONG), label = "veil")
    val toggleControls = { controlsHidden = !controlsHidden }
    var lightPicture by remember { mutableStateOf(false) }
    val lightScene = sceneStage && sceneSource != null && lightPicture

    Box(
        modifier = Modifier
            .fillMaxSize()
            .background(smoothAmbient.deepBase)
            .pointerInput(stageStyle) {
                // The lyric list handles vertical drags first. The header is always draggable.
                // The player follows the finger; release past the threshold (or a quick fling) closes it,
                // and the host then shrinks it back into the mini player from where it was left.
                val tracker = VelocityTracker()
                fun restore() {
                    scope.launch {
                        if (snapBack) dragOffsetY.snapTo(0f)
                        else dragOffsetY.animateTo(0f, spring(stiffness = Spring.StiffnessMediumLow))
                    }
                }
                detectVerticalDragGestures(
                    onDragStart = { tracker.resetTracking() },
                    onDragEnd = {
                        val velocity = tracker.calculateVelocity().y
                        if (PlayerMotionMath.shouldDismiss(dragOffsetY.value, velocity, size.height.toFloat(), density)) {
                            dismiss()
                        } else {
                            restore()
                        }
                    },
                    onDragCancel = { restore() },
                    onVerticalDrag = { change, amount ->
                        val offset = PlayerMotionMath.dragTo(dragOffsetY.value, amount)
                        // Track the drag distance (the layer moves under the finger, so local positions don't).
                        tracker.addPosition(change.uptimeMillis, androidx.compose.ui.geometry.Offset(0f, offset))
                        scope.launch { dragOffsetY.snapTo(offset) }
                    },
                )
            },
    ) {
        // Background: chosen scene image or blurred cover (沉浸场景), or the deep silk ambient glow.
        if (sceneStage && sceneSource != null) {
            com.markio520.cloudymusic.ui.components.SceneBackground(
                source = sceneSource,
                mode = com.markio520.cloudymusic.ui.components.SceneMode.PLAYER,
                dark = true,
                dynamic = sceneDynamic,
                onLightScene = { lightPicture = it },
            )
        } else {
            AmbientGlowCanvas(ambient = smoothAmbient, isScene = sceneStage)
        }
        if (veilAlpha > 0f) {
            Box(Modifier.fillMaxSize().alpha(veilAlpha).background(FullLyricsVeil))
        }

        val content = Modifier.fillMaxSize().statusBarsPadding().sideInsets().navigationBarsPadding()
        var songMenu by remember(track.identityKey) { mutableStateOf(false) }
        val topBar: @Composable () -> Unit = {
            PlayerTopBar(
                title = if (isPrivateFm) "私人 FM" else track.title,
                subtitle = if (isPrivateFm) listOf(track.title, track.artist).filter { it.isNotBlank() }.joinToString(" · ") else track.artist,
                chromeAlpha = chromeAlpha,
                onDismiss = onDismiss,
                onMore = { onOpenMore(PlayerMoreSubPanel.MENU) },
                onSongMenu = { songMenu = true },
            )
            CloudyMenuSheet(expanded = songMenu, onDismissRequest = { songMenu = false }) {
                fun pick(open: (TrackItem) -> Unit) {
                    songMenu = false
                    open(track)
                }
                if (track.artist.isNotBlank()) {
                    CloudyMenuItem("歌手：${track.artist}", Icons.Rounded.Person, onClick = { pick(onOpenArtist) })
                }
                if (track.album.isNotBlank()) {
                    CloudyMenuItem("专辑：${track.album}", CloudyIcons.Disc, onClick = { pick(onOpenAlbum) })
                }
                CloudyMenuItem("歌曲信息", CloudyIcons.Info, onClick = { pick(onShowDetails) })
            }
            if (playback.errorMessage != null) {
                PlaybackErrorBanner(
                    message = playback.errorMessage,
                    hint = playback.recoveryHint,
                    accent = c.accentBright,
                    onRetry = onRetryPlayback,
                    onSkip = onNext.takeIf { playback.waitingForNetwork },
                    onClose = onDismissError,
                )
            }
        }
        val stage: @Composable () -> Unit = {
            CompositionLocalProvider(LocalLightScene provides lightScene) {
            // Swiping belongs to the stage, separate from transport actions.
            Box(
                modifier = Modifier
                    .fillMaxSize()
                    .offset { IntOffset(dragOffsetX.value.roundToInt(), 0) }
                    .pointerInput(Unit) { detectTapGestures(onTap = { toggleControls() }) }
                    .pointerInput(dragOffsetX, stageStyle) {
                        if (!stageSwipeSkips(swipeToSkip, lyricsOpen)) {
                            // Consume drags beyond touch slop so the stage does not treat them as taps.
                            detectHorizontalDragGestures { change, _ -> change.consume() }
                        } else {
                            val threshold = 56.dp.toPx()
                            fun restore() {
                                scope.launch {
                                    if (snapBack) dragOffsetX.snapTo(0f) else dragOffsetX.animateTo(0f, spring())
                                }
                            }
                            detectHorizontalDragGestures(
                                onDragEnd = {
                                    when {
                                        dragOffsetX.value < -threshold -> {
                                            nextSong()
                                            scope.launch { dragOffsetX.snapTo(0f) }
                                        }
                                        dragOffsetX.value > threshold -> {
                                            previousSong(true)
                                            scope.launch { dragOffsetX.snapTo(0f) }
                                        }
                                        else -> restore()
                                    }
                                },
                                onDragCancel = { restore() },
                                onHorizontalDrag = { _, dragAmount ->
                                    val next = (dragOffsetX.value + dragAmount).coerceIn(-threshold * 2, threshold * 2)
                                    scope.launch { dragOffsetX.snapTo(next) }
                                },
                            )
                        }
                    },
            ) {
                PlayerStage(track.identityKey, stageStyle, lyricsOpen && sceneStage) { style, sceneLyrics ->
                    when {
                        style == PlayerStageStyle.SCENE && sceneLyrics -> {
                            ImmersiveLyricsView(
                                lines = lines,
                                activeIndex = activeLyricIndex,
                                smoothPosition = smoothLyricPos,
                                accentHighlight = c.accentBright,
                                fontScale = lyricsPrefs.fontScale,
                                displayMode = lyricsPrefs.displayMode,
                                karaoke = karaoke,
                                ink = lyricInk,
                                wholeLine = lyricsPrefs.wholeLine,
                                blurOthers = blurOthers,
                                sceneStyle = true,
                                centered = lyricsPrefs.centered,
                                motion = motion,
                                onSeek = seekLyric,
                                onCopied = { onLyricMessage("已复制这句歌词") },
                                onMakeCard = { cardFrom = it },
                                onTapEmpty = { lyricsOpen = false },
                            )
                        }
                        style == PlayerStageStyle.SCENE -> {
                            SceneLyricHeadline(
                                lines = lines,
                                activeIndex = activeLyricIndex,
                                smoothPosition = smoothLyricPos,
                                displayMode = lyricsPrefs.displayMode,
                                karaoke = karaoke,
                                ink = lyricInk,
                                fontScale = lyricsPrefs.fontScale,
                                compact = short,
                                motion = motion,
                                onOpenLyrics = { lyricsOpen = true },
                            )
                        }
                        style == PlayerStageStyle.VINYL -> {
                            val currentLyric = lines.getOrNull(activeLyricIndex.value)?.let {
                                primaryLyricText(it, lyricsPrefs.displayMode)
                            }.orEmpty()
                            Box(
                                modifier = Modifier.fillMaxSize(),
                                contentAlignment = Alignment.Center,
                            ) {
                                Column(horizontalAlignment = Alignment.CenterHorizontally) {
                                    // Reserve the lyric's full line before measuring the disc.
                                    Box(Modifier.weight(1f, fill = false)) {
                                        VinylStage(
                                            coverUri = track.coverUri,
                                            ambient = smoothAmbient,
                                            isPlaying = playback.isPlaying,
                                            onTap = { lyricsOpen = true },
                                        )
                                    }
                                    if (!short && currentLyric.isNotBlank()) {
                                        Spacer(Modifier.height(18.dp))
                                        Text(
                                            text = currentLyric,
                                            fontSize = 14.sp,
                                            color = Color.White.copy(alpha = 0.74f),
                                            maxLines = 1,
                                            overflow = TextOverflow.Ellipsis,
                                            modifier = Modifier
                                                .clip(RoundedCornerShape(12.dp))
                                                .clickable { lyricsOpen = true }
                                                .heightIn(min = 48.dp)
                                                .wrapContentHeight()
                                                .padding(horizontal = 12.dp),
                                        )
                                    }
                                }
                            }
                        }
                        else -> {
                            ImmersiveLyricsView(
                                lines = lines,
                                activeIndex = activeLyricIndex,
                                smoothPosition = smoothLyricPos,
                                accentHighlight = c.accentBright,
                                fontScale = lyricsPrefs.fontScale,
                                displayMode = lyricsPrefs.displayMode,
                                karaoke = karaoke,
                                ink = lyricInk,
                                wholeLine = lyricsPrefs.wholeLine,
                                blurOthers = blurOthers,
                                sceneStyle = false,
                                centered = lyricsPrefs.centered,
                                motion = motion,
                                onSeek = seekLyric,
                                onCopied = { onLyricMessage("已复制这句歌词") },
                                onMakeCard = { cardFrom = it },
                                onTapEmpty = { if (lyricsOpen) lyricsOpen = false else toggleControls() },
                            )
                        }
                    }
                }
            }
            }
        }
        val bottom: @Composable () -> Unit = {
            Column {
            if (offsetBar) LyricOffsetBar(offset, onAdjustOffset, onCloseOffsetBar)
            Box {
            PlayerBottomControls(
                modifier = Modifier.alpha(chromeAlpha).then(if (controlsHidden) Modifier.clearAndSetSemantics {} else Modifier),
                short = short,
                songKey = track.identityKey,
                enabled = !controlsHidden,
                isPrivateFm = isPrivateFm,
                playModeIcon = playModeIcon(playback.playMode),
                playModeLabel = playback.playMode.label,
                isFavorite = isFavorite,
                isDownloaded = isDownloaded,
                isPlaying = playback.isPlaying,
                positionText = {
                    formatPlayerTime(if (isScrubbing) (scrubPosition.toDouble() * effectiveDuration).toLong() else position())
                },
                durationText = formatPlayerTime(effectiveDuration),
                fraction = sliderFraction,
                onScrub = { frac ->
                    isScrubbing = true
                    scrubPosition = frac
                },
                onScrubFinished = {
                    if (isScrubbing) {
                        isScrubbing = false
                        onSeek((scrubPosition.toDouble() * effectiveDuration).toLong())
                    }
                },
                onScrubCancelled = { isScrubbing = false },
                onCyclePlayMode = onCyclePlayMode,
                onOpenPlayModePanel = { onOpenMore(PlayerMoreSubPanel.PLAY_MODE) },
                onAddToPlaylist = { onAddToPlaylist(track) },
                onToggleFavorite = { onToggleFavorite(track) },
                onOpenQueue = { onQueueChange(true) },
                onDislike = { onFmDislike(track) },
                onReduceArtist = { onFmReduceArtist(track) },
                onDownload = { onDownload(track) },
                onTogglePlay = {
                    haptics.performHapticFeedback(HapticFeedbackType.LongPress)
                    onTogglePlay()
                },
                onNext = onNext,
                onPrevious = { onPrevious(false) },
            )
            // Hidden controls: a tap where they were brings them back, like a tap on the stage.
            if (controlsHidden) {
                Box(
                    Modifier.matchParentSize().clickable(
                        interactionSource = remember { MutableInteractionSource() },
                        indication = null,
                        onClickLabel = "显示播放控件",
                        onClick = { controlsHidden = false },
                    ),
                )
            }
            }
            }
        }
        if (short) {
            Row(content.padding(horizontal = 10.dp), verticalAlignment = Alignment.CenterVertically) {
                Box(Modifier.weight(0.46f)) { stage() }
                Column(Modifier.weight(0.54f).verticalScroll(rememberScrollState()), verticalArrangement = Arrangement.Center) {
                    topBar()
                    Spacer(Modifier.height(8.dp))
                    bottom()
                }
            }
        } else {
            Column(content) {
                topBar()
                Box(Modifier.weight(1f)) { stage() }
                bottom()
            }
        }
    }
    cardFrom?.let { from ->
        LyricCardSheet(
            track = track,
            lines = lines,
            from = from,
            displayMode = lyricsPrefs.displayMode,
            palette = ambient,
            onFailed = { onLyricMessage("无法生成歌词卡片") },
            onDismiss = { cardFrom = null },
        )
    }
}

/** A new song discards the old interactive layer. Crossfade only between stages of one song. */
@Composable
private fun PlayerStage(
    songKey: String,
    style: PlayerStageStyle,
    fullScene: Boolean,
    content: @Composable (PlayerStageStyle, Boolean) -> Unit,
) {
    val reduce = LocalReduceMotion.current
    val entrance = remember(songKey, reduce) { Animatable(if (reduce) 1f else 0f) }
    LaunchedEffect(entrance) {
        if (!reduce) entrance.animateTo(1f, Motion.tween(Motion.MEDIUM, Motion.Decelerate))
    }
    key(songKey) {
        AnimatedContent(
            targetState = style to fullScene,
            transitionSpec = {
                fadeIn(Motion.tween(if (reduce) 0 else Motion.LONG, Motion.Decelerate)) togetherWith
                    fadeOut(Motion.tween(if (reduce) 0 else Motion.SHORT, Motion.Accelerate))
            },
            label = "playerStage",
            modifier = Modifier.fillMaxSize().graphicsLayer {
                alpha = 0.85f + 0.15f * entrance.value
                translationY = 5.dp.toPx() * (1f - entrance.value)
            },
        ) { (stage, lyrics) -> content(stage, lyrics) }
    }
}

/** Reading along needs the screen: on while the lyrics are open, and for a minute after a pause. */
@Composable
private fun KeepScreenOn(showing: Boolean, playing: Boolean) {
    val view = LocalView.current
    LaunchedEffect(view, showing, playing) {
        if (showing && !playing && view.keepScreenOn) delay(60_000L)
        view.keepScreenOn = showing && playing
    }
    DisposableEffect(view) { onDispose { view.keepScreenOn = false } }
}

/** −0.5 · value · +0.5. Tapping the value sets it back. */
@Composable
private fun LyricOffsetBar(offsetMs: Long, onAdjust: (Long) -> Unit, onClose: () -> Unit) {
    val step = com.markio520.cloudymusic.model.LyricsUserPrefs.OFFSET_STEP_MS
    Row(
        modifier = Modifier
            .fillMaxWidth()
            .padding(horizontal = 20.dp, vertical = 6.dp)
            .clip(CircleShape)
            .background(Color.Black.copy(alpha = 0.5f))
            .padding(start = 44.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.Center,
    ) {
        @Composable
        fun action(text: String, label: String, modifier: Modifier = Modifier, onClick: () -> Unit) = Box(
            modifier.height(44.dp).clip(CircleShape).clickable(onClickLabel = label, onClick = onClick),
            contentAlignment = Alignment.Center,
        ) { Text(text, fontSize = 14.sp, fontWeight = FontWeight.SemiBold, color = Color.White, maxLines = 1) }
        action("−0.5", "歌词延后半秒", Modifier.width(56.dp)) { onAdjust(-step) }
        action("%+.1f 秒".format(offsetMs / 1000.0), "恢复为零", Modifier.weight(1f)) { onAdjust(-offsetMs) }
        action("+0.5", "歌词提前半秒", Modifier.width(56.dp)) { onAdjust(step) }
        IconButton(onClick = onClose, modifier = Modifier.size(44.dp)) {
            Icon(CloudyIcons.Close, "关闭时间偏移", tint = Color.White.copy(alpha = 0.72f), modifier = Modifier.size(16.dp))
        }
    }
}

/** 52 high: ⌄ (44) · centered title 15/600 + subtitle 11.5 · ⋯ (44). Side buttons fade with the controls. */
@Composable
private fun PlayerTopBar(
    title: String,
    subtitle: String,
    chromeAlpha: Float,
    onDismiss: () -> Unit,
    onMore: () -> Unit,
    /** Tap on the title or the line under it: 歌手 / 专辑 / 歌曲信息. */
    onSongMenu: () -> Unit,
) {
    Row(
        modifier = Modifier.fillMaxWidth().heightIn(min = 52.dp).padding(horizontal = 8.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        IconButton(
            onClick = onDismiss,
            enabled = chromeAlpha > 0.5f,
            modifier = Modifier.size(48.dp).alpha(chromeAlpha),
        ) {
            Icon(CloudyIcons.ChevronDown, "收起播放页", tint = Color.White, modifier = Modifier.size(22.dp))
        }
        Column(
            modifier = Modifier.weight(1f).padding(horizontal = 6.dp)
                .clip(RoundedCornerShape(6.dp))
                .clickable(onClickLabel = "歌手、专辑与歌曲信息", onClick = onSongMenu)
                .heightIn(min = 48.dp),
            verticalArrangement = Arrangement.Center,
            horizontalAlignment = Alignment.CenterHorizontally,
        ) {
            Text(
                text = title,
                style = TextStyle(fontSize = 15.sp, fontWeight = FontWeight.SemiBold, color = Color.White, shadow = TitleShadow),
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
            )
            if (subtitle.isNotBlank()) {
                Text(
                    text = subtitle,
                    style = TextStyle(fontSize = 11.5.sp, color = Color.White.copy(alpha = 0.75f), shadow = TitleShadow),
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                )
            }
        }
        IconButton(
            onClick = onMore,
            enabled = chromeAlpha > 0.5f,
            modifier = Modifier.size(48.dp).alpha(chromeAlpha),
        ) {
            Icon(CloudyIcons.More, "更多播放选项", tint = Color.White, modifier = Modifier.size(22.dp))
        }
    }
}

@Composable
private fun PlaybackErrorBanner(message: String, hint: String?, accent: Color, onRetry: () -> Unit, onSkip: (() -> Unit)?, onClose: () -> Unit) {
    Row(
        modifier = Modifier
            .fillMaxWidth()
            .padding(start = 12.dp, end = 12.dp, bottom = 6.dp)
            .clip(RoundedCornerShape(CloudyCorners.Small))
            .background(Color(0xCC2B1418))
            .semantics { liveRegion = LiveRegionMode.Polite }
            .padding(start = 12.dp, top = 8.dp, end = 4.dp, bottom = 8.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.SpaceBetween,
    ) {
        Column(Modifier.weight(1f)) {
            Text(message, fontSize = 12.sp, color = Color.White, maxLines = 2, overflow = TextOverflow.Ellipsis)
            hint?.let {
                Text(it, fontSize = 11.5.sp, color = Color.White.copy(alpha = 0.72f), maxLines = 1, overflow = TextOverflow.Ellipsis)
            }
        }
        listOfNotNull(onSkip?.let { "跳过" to it }, "重试" to onRetry).forEach { (label, action) ->
            Box(
                Modifier.clip(CircleShape).clickable(onClick = action)
                    .widthIn(min = 48.dp).heightIn(min = 48.dp).padding(horizontal = 5.dp),
                contentAlignment = Alignment.Center,
            ) {
                Text(
                    text = label, fontSize = 12.5.sp, fontWeight = FontWeight.Bold,
                    color = if (label == "跳过") Color.White else lerp(accent, Color.White, 0.42f),
                )
            }
        }
        IconButton(onClick = onClose, modifier = Modifier.size(48.dp)) {
            Icon(CloudyIcons.Close, "关闭提示", tint = Color.White.copy(alpha = 0.86f), modifier = Modifier.size(20.dp))
        }
    }
}

/**
 * Bottom rows (08 / 12). Row 1: left 播放模式 + 加到歌单 (FM: 不喜欢 + 加到歌单), right 红心 + 播放队列
 * (FM: 红心 + 下载). Row 2: time · thin progress · total · previous (not in FM) · pause ·
 * next. On narrow screens transport keys have their own row. Long-press 播放模式 for the list.
 */
@OptIn(ExperimentalFoundationApi::class)
@Composable
private fun PlayerBottomControls(
    modifier: Modifier,
    short: Boolean,
    songKey: String,
    enabled: Boolean,
    isPrivateFm: Boolean,
    playModeIcon: androidx.compose.ui.graphics.vector.ImageVector,
    playModeLabel: String,
    isFavorite: Boolean,
    isDownloaded: Boolean,
    isPlaying: Boolean,
    positionText: () -> String,
    durationText: String,
    fraction: () -> Float,
    onScrub: (Float) -> Unit,
    onScrubFinished: () -> Unit,
    onScrubCancelled: () -> Unit,
    onCyclePlayMode: () -> Unit,
    onOpenPlayModePanel: () -> Unit,
    onAddToPlaylist: () -> Unit,
    onToggleFavorite: () -> Unit,
    onOpenQueue: () -> Unit,
    onDislike: () -> Unit,
    onReduceArtist: () -> Unit,
    onDownload: () -> Unit,
    onTogglePlay: () -> Unit,
    onNext: () -> Unit,
    onPrevious: () -> Unit,
) {
    val soft = Color.White.copy(alpha = 0.88f)
    // Measure the controls column itself: in landscape this can be half the screen.
    Column(modifier.fillMaxWidth().padding(start = 16.dp, end = 16.dp, bottom = if (short) 0.dp else 36.dp)) {
        Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(2.dp)) {
            if (isPrivateFm) {
                Box(
                    modifier = Modifier
                        .size(48.dp)
                        .clip(CircleShape)
                        .combinedClickable(
                            enabled = enabled,
                            onClickLabel = "不喜欢",
                            onLongClickLabel = "少推这位歌手",
                            onClick = onDislike,
                            onLongClick = onReduceArtist,
                        ),
                    contentAlignment = Alignment.Center,
                ) {
                    Icon(CloudyIcons.Dislike, "不喜欢（长按少推这位歌手）", tint = soft, modifier = Modifier.size(20.dp))
                }
            } else {
                Box(
                    modifier = Modifier
                        .size(48.dp)
                        .clip(CircleShape)
                        .combinedClickable(
                            enabled = enabled,
                            onClickLabel = "切换播放模式",
                            onLongClickLabel = "选择播放模式",
                            onClick = onCyclePlayMode,
                            onLongClick = onOpenPlayModePanel,
                        ),
                    contentAlignment = Alignment.Center,
                ) {
                    Icon(playModeIcon, "播放模式：$playModeLabel", tint = soft, modifier = Modifier.size(20.dp))
                }
            }
            BarIcon(CloudyIcons.PlaylistAdd, "加到歌单", soft, enabled, onAddToPlaylist)
            Spacer(Modifier.weight(1f))
            BarIcon(
                icon = if (isFavorite) CloudyIcons.HeartFilled else CloudyIcons.Heart,
                description = if (isFavorite) "取消喜欢" else "喜欢",
                tint = if (isFavorite) Color(0xFFFF6B72) else soft,
                enabled = enabled,
                onClick = onToggleFavorite,
                iconModifier = Modifier.heartBounce(isFavorite, songKey),
            )
            if (isPrivateFm) {
                BarIcon(
                    icon = if (isDownloaded) Icons.Rounded.DownloadDone else CloudyIcons.Download,
                    description = if (isDownloaded) "已下载" else "下载",
                    tint = soft,
                    enabled = enabled,
                    onClick = onDownload,
                )
            } else {
                BarIcon(CloudyIcons.Playlist, "播放队列", soft, enabled, onOpenQueue)
            }
        }
        val progress: @Composable androidx.compose.foundation.layout.RowScope.() -> Unit = {
            val timeStyle = MaterialTheme.typography.labelMedium.copy(
                fontSize = 11.5.sp, fontWeight = FontWeight.Normal, lineHeight = TextUnit.Unspecified, color = Color.White.copy(alpha = 0.8f),
            )
            // Changes once a second, and only here.
            val elapsed by remember(positionText) { derivedStateOf(positionText) }
            Text(elapsed, style = timeStyle, modifier = Modifier.widthIn(min = 30.dp), maxLines = 1, softWrap = false)
            key(songKey) {
                CloudyScrubBar(
                    value = fraction,
                    onValueChange = { if (enabled) onScrub(it) },
                    onValueChangeFinished = { if (enabled) onScrubFinished() else onScrubCancelled() },
                    onValueChangeCancelled = onScrubCancelled,
                    inactiveColor = Color.White.copy(alpha = 0.3f),
                    activeColor = Color.White,
                    stateText = "$elapsed / $durationText",
                    modifier = Modifier.weight(1f).padding(horizontal = 10.dp),
                )
            }
            Box(Modifier.widthIn(min = 30.dp), contentAlignment = Alignment.CenterEnd) {
                Text(durationText, style = timeStyle, maxLines = 1, softWrap = false)
            }
        }
        val transport: @Composable () -> Unit = {
            if (!isPrivateFm) {
                Box(
                    modifier = Modifier.size(48.dp).clip(CircleShape).clickable(enabled = enabled, onClick = onPrevious),
                    contentAlignment = Alignment.Center,
                ) {
                    Icon(CloudyIcons.Previous, "上一首", tint = Color.White, modifier = Modifier.size(20.dp))
                }
            }
            Box(
                modifier = Modifier.size(48.dp).clip(CircleShape).clickable(enabled = enabled, onClick = onTogglePlay),
                contentAlignment = Alignment.Center,
            ) {
                Icon(
                    imageVector = if (isPlaying) CloudyIcons.Pause else CloudyIcons.Play,
                    contentDescription = if (isPlaying) "暂停" else "播放",
                    tint = Color.White,
                    modifier = Modifier.size(28.dp),
                )
            }
            Box(
                modifier = Modifier.size(48.dp).clip(CircleShape).clickable(enabled = enabled, onClick = onNext),
                contentAlignment = Alignment.Center,
            ) {
                Icon(CloudyIcons.Next, "下一首", tint = Color.White, modifier = Modifier.size(20.dp))
            }
        }
        BoxWithConstraints(Modifier.fillMaxWidth()) {
            val buttons = if (isPrivateFm) 96.dp else 144.dp
            val clocks = (if (durationText.length >= 7) 118.dp else 72.dp) * LocalDensity.current.fontScale
            if (maxWidth < buttons + clocks + 100.dp) {
                Column {
                    Row(Modifier.fillMaxWidth().height(48.dp), verticalAlignment = Alignment.CenterVertically) { progress() }
                    Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.Center) { transport() }
                }
            } else {
                Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically) {
                    progress()
                    Spacer(Modifier.width(8.dp))
                    transport()
                }
            }
        }
    }
}

@Composable
private fun BarIcon(
    icon: androidx.compose.ui.graphics.vector.ImageVector,
    description: String,
    tint: Color,
    enabled: Boolean,
    onClick: () -> Unit,
    iconModifier: Modifier = Modifier,
) {
    IconButton(onClick = onClick, enabled = enabled, modifier = Modifier.size(48.dp)) {
        Icon(icon, description, tint = tint, modifier = iconModifier.size(20.dp))
    }
}

/** Lyric text for the chosen display mode (原文 / 翻译 / 音译 / 双语 → 原文 as the main line). */
internal fun primaryLyricText(line: LyricLine, mode: LyricDisplayMode): String = when (mode) {
    LyricDisplayMode.TRANSLATION -> line.translation.ifBlank { line.text }
    LyricDisplayMode.ROMAN -> line.roman.ifBlank { line.text }
    else -> line.text
}

/** Karaoke runs on the original text only; translation / romanization lines stay static. */
private fun karaokeApplies(karaoke: KaraokeStyle, mode: LyricDisplayMode, line: LyricLine): Boolean =
    karaoke != KaraokeStyle.OFF && line.text.isNotBlank() &&
        (mode == LyricDisplayMode.ORIGINAL || mode == LyricDisplayMode.BILINGUAL ||
            (mode == LyricDisplayMode.TRANSLATION && line.translation.isBlank()) ||
            (mode == LyricDisplayMode.ROMAN && line.roman.isBlank()))

/**
 * 08: current line 27/800 (line height 40) with per-character karaoke, next line 16/600 at 60%,
 * starting 92 dp under the top bar, 28 dp side margins. Tapping the lyric opens the full list (09);
 * taps elsewhere fall through to the stage (toggle controls).
 */
@Composable
private fun SceneLyricHeadline(
    lines: List<LyricLine>,
    activeIndex: State<Int>,
    smoothPosition: State<Long>,
    displayMode: LyricDisplayMode,
    karaoke: KaraokeStyle,
    fontScale: Float,
    compact: Boolean,
    onOpenLyrics: () -> Unit,
    ink: Color = Color.White,
    /** One of the styles that share a timing contract with the desktop; null for 经典. */
    motion: LyricMotionSource? = null,
) {
    val index = if (motion != null) -1 else activeIndex.value
    val current = lines.getOrNull(index)
    val next = lines.getOrNull(index + 1)
    val reduce = LocalReduceMotion.current
    val mainStyle = TextStyle(
        fontSize = (27f * fontScale).sp,
        lineHeight = (40f * fontScale).sp,
        fontWeight = FontWeight.ExtraBold,
        letterSpacing = 0.5.sp,
        color = ink,
        shadow = LyricShadow,
    )
    val subStyle = TextStyle(
        fontSize = (16f * fontScale).sp,
        lineHeight = (24f * fontScale).sp,
        fontWeight = FontWeight.SemiBold,
        color = Color.White.copy(alpha = 0.6f),
        shadow = LyricShadow,
    )
    val noTap = remember { MutableInteractionSource() }
    val light = LocalLightScene.current
    Column(
        modifier = Modifier
            .fillMaxWidth()
            // AnimatedContent hands its fillMaxSize constraints down; without this the tap target
            // covers the whole stage and a tap on empty space opens the lyrics instead of hiding the controls (08b).
            .wrapContentHeight(Alignment.Top)
            .padding(start = 28.dp, end = 28.dp, top = if (compact) 12.dp else 92.dp)
            .clickable(interactionSource = noTap, indication = null, onClickLabel = "展开歌词", onClick = onOpenLyrics),
    ) {
        when {
            lines.isEmpty() -> Text("纯音乐，请欣赏", style = subStyle)
            motion != null -> LyricMotionHeadline(
                lines, motion, displayMode,
                main = mainStyle.copy(shadow = null), sub = subStyle.copy(shadow = null), ink = ink, shadow = LyricShadow,
            )
            current == null -> {
                // Before the first line: show what comes next, dimmed.
                Text(primaryLyricText(lines.first(), displayMode), style = subStyle, maxLines = 2, overflow = TextOverflow.Ellipsis)
            }
            else -> {
                // Advance both languages as one layer. Overlapping two crossfades makes
                // neither line legible when seeking or reversing in the middle of a word.
                val progress = remember(index, reduce) { Animatable(if (reduce) 1f else 0f) }
                LaunchedEffect(progress) {
                    if (progress.value < 1f) progress.animateTo(1f, Motion.tween(Motion.MEDIUM, Motion.Decelerate))
                }
                Column(Modifier.graphicsLayer {
                    translationY = 8.dp.toPx() * (1f - progress.value)
                    alpha = 0.72f + 0.28f * progress.value
                }) {
                    if (karaokeApplies(karaoke, displayMode, current)) {
                        KaraokeLine(
                            line = current,
                            nextStartMs = next?.startMs,
                            position = smoothPosition,
                            style = mainStyle,
                            intensity = karaoke.intensity,
                            dimAlpha = 0.58f,
                            uniform = lines.size == 1 && current.words.isEmpty(),
                            fadeOutWhenSung = lines.size > 1,
                        )
                    } else {
                        Text(primaryLyricText(current, displayMode).ifBlank { "♪" }, style = mainStyle, maxLines = 3, overflow = TextOverflow.Ellipsis)
                    }
                    val sub = when {
                        displayMode == LyricDisplayMode.BILINGUAL && current.translation.isNotBlank() -> current.translation
                        displayMode == LyricDisplayMode.BILINGUAL && current.roman.isNotBlank() -> current.roman
                        next != null -> primaryLyricText(next, displayMode)
                        else -> ""
                    }
                    if (sub.isNotBlank()) {
                        Spacer(Modifier.height(14.dp))
                        // Not the line to come, which stands here when there is no translation.
                        val translated = displayMode == LyricDisplayMode.BILINGUAL && current.translation.isNotBlank()
                        TranslationText(sub, subStyle, light && translated, 0.95f, maxLines = 2, overflow = TextOverflow.Ellipsis)
                    }
                }
            }
        }
    }
}

@Composable
private fun AmbientGlowCanvas(ambient: AmbientPalette, isScene: Boolean) {
    Canvas(modifier = Modifier.fillMaxSize()) {
        if (isScene) {
            drawRect(
                brush = Brush.verticalGradient(
                    0.0f to lerp(ambient.primaryGlow, Color(0xFF1D3E6E), 0.45f),
                    0.45f to lerp(ambient.secondaryGlow, Color(0xFF3E618C), 0.35f),
                    0.78f to ambient.secondaryGlow,
                    1.0f to ambient.deepBase,
                ),
            )
            drawRect(
                brush = Brush.radialGradient(
                    colors = listOf(Color(0x55FFD8B4), Color.Transparent),
                    center = Offset(size.width * 0.52f, size.height * 0.48f),
                    radius = size.width * 0.68f,
                ),
            )
        } else {
            drawRect(
                brush = Brush.verticalGradient(
                    listOf(ambient.primaryGlow, ambient.secondaryGlow, ambient.deepBase),
                ),
            )
            drawRect(
                brush = Brush.radialGradient(
                    colors = listOf(ambient.primaryGlow.copy(alpha = 0.58f), Color.Transparent),
                    center = Offset(size.width * 0.22f, size.height * 0.24f),
                    radius = size.width * 0.85f,
                ),
            )
            drawRect(
                brush = Brush.radialGradient(
                    colors = listOf(ambient.secondaryGlow.copy(alpha = 0.45f), Color.Transparent),
                    center = Offset(size.width * 0.82f, size.height * 0.68f),
                    radius = size.width * 0.78f,
                ),
            )
        }
    }
}

@Composable
private fun VinylStage(
    coverUri: String,
    ambient: AmbientPalette,
    isPlaying: Boolean,
    onTap: () -> Unit,
) {
    // Follows the display's frame clock and stays still when system animations are off.
    val angle = com.markio520.cloudymusic.ui.components.rememberDiscRotation(isPlaying)

    val tonearmAngle by animateFloatAsState(
        // At -30° the tip is on the grooves, outside the artwork. Park beyond the rim.
        targetValue = if (isPlaying) -30f else -49f,
        animationSpec = tween(durationMillis = if (stillDecor()) 0 else 420, easing = FastOutSlowInEasing),
        label = "tonearm",
    )

    androidx.compose.foundation.layout.BoxWithConstraints(
        modifier = Modifier.fillMaxWidth().clickable(onClickLabel = "展开歌词", onClick = onTap),
        contentAlignment = Alignment.Center,
    ) {
        val diameter = minOf(maxWidth, maxHeight, 282.dp)
        Box(Modifier.size(diameter), contentAlignment = Alignment.Center) {
            Box(
                modifier = Modifier
                    .fillMaxSize()
                    .clip(CircleShape)
                    .background(Color.White.copy(alpha = 0.06f))
                    .border(1.dp, Color.White.copy(alpha = 0.12f), CircleShape),
                contentAlignment = Alignment.Center,
            ) {
                Box(
                    modifier = Modifier
                        .size(diameter * .936f)
                        .graphicsLayer { rotationZ = angle.value },
                    contentAlignment = Alignment.Center,
                ) {
                    Canvas(modifier = Modifier.fillMaxSize()) {
                        val r = size.minDimension / 2f
                        drawCircle(
                            brush = Brush.radialGradient(
                                colors = listOf(Color(0xFF1F222C), Color(0xFF0E1016), Color(0xFF191C24), Color(0xFF0B0C10)),
                                radius = r,
                            ),
                        )
                        drawCircle(
                            brush = Brush.sweepGradient(
                                colors = listOf(
                                    Color.Transparent,
                                    Color.White.copy(alpha = 0.09f),
                                    Color.Transparent,
                                    Color.White.copy(alpha = 0.07f),
                                    Color.Transparent,
                                ),
                            ),
                        )
                        for (step in 1..9) {
                            val grooveR = r * (0.66f + step * 0.034f)
                            drawCircle(
                                color = Color.White.copy(alpha = if (step % 2 == 0) 0.055f else 0.03f),
                                radius = grooveR,
                                style = Stroke(width = 1.1f),
                            )
                        }
                    }
                    Box(
                        modifier = Modifier
                            .size(diameter * .567f)
                            .clip(CircleShape)
                            .background(Brush.linearGradient(listOf(ambient.primaryGlow, ambient.secondaryGlow, ambient.deepBase)))
                            .border(2.dp, Color.White.copy(alpha = 0.16f), CircleShape),
                        contentAlignment = Alignment.Center,
                    ) {
                        var missing by rememberMissingCover(coverUri)
                        if (!missing) {
                            AsyncImage(
                                model = coverUri,
                                onError = { missing = true },
                                contentDescription = null,
                                contentScale = ContentScale.Crop,
                                modifier = Modifier.fillMaxSize(),
                            )
                        } else {
                            Icon(
                                imageVector = Icons.Rounded.MusicNote,
                                contentDescription = null,
                                tint = Color.White.copy(alpha = 0.76f),
                                modifier = Modifier.offset(y = -diameter * 0.124f).size(diameter * 0.17f),
                            )
                        }
                        Box(
                            modifier = Modifier
                                .size(diameter * 0.058f)
                                .clip(CircleShape)
                                .background(Color(0xFF0E1016))
                                .border(1.5.dp, Color.White.copy(alpha = 0.35f), CircleShape),
                        )
                    }
                }
            }

            // Metallic Tonearm overlay with top-right mechanical pivot
            Canvas(
                modifier = Modifier
                    .align(Alignment.TopEnd)
                    .padding(end = diameter * .06f)
                    .size(diameter * .39f, diameter * .50f)
                    .graphicsLayer {
                        transformOrigin = TransformOrigin(0.72f, 0.12f)
                        rotationZ = tonearmAngle
                    },
            ) {
                val pivot = Offset(size.width * 0.72f, size.height * .12f)
                val elbow = Offset(size.width * 0.48f, size.height * 0.62f)
                val stylus = Offset(size.width * 0.24f, size.height * 0.86f)
                val unit = size.width / 105f
                drawLine(Color(0xFFD5DCE8), pivot, elbow, 6f * unit, StrokeCap.Round)
                drawLine(Color(0xFFB8C1D1), elbow, stylus, 5f * unit, StrokeCap.Round)
                drawLine(Color(0xFFE5EAF2), stylus + (elbow - stylus) * 0.32f, stylus, 10f * unit, StrokeCap.Round)
                drawCircle(Color(0xFFE5EAF2), 13f * unit, pivot)
                drawCircle(Color(0xFF2B3140), 6f * unit, pivot)
            }
        }
        }
}

/**
 * Scrolling lyric list. [sceneStyle] = 09 over the scene: left aligned, inactive 17/600 at 50%,
 * the current line 20/800 kept near the vertical center; otherwise the 流光 look (24 / 17).
 * The current line uses the karaoke animation when enabled. Tap a line to seek; tap empty space
 * for [onTapEmpty], long-press a line to copy it, play from it or make a card. Auto-follow pauses for 3.5 s after the user scrolls.
 */
@OptIn(ExperimentalFoundationApi::class)
@Composable
private fun ImmersiveLyricsView(
    lines: List<LyricLine>,
    activeIndex: State<Int>,
    smoothPosition: State<Long>,
    accentHighlight: Color,
    fontScale: Float = 1.0f,
    displayMode: LyricDisplayMode = LyricDisplayMode.BILINGUAL,
    karaoke: KaraokeStyle = KaraokeStyle.LARGE,
    sceneStyle: Boolean = false,
    centered: Boolean = false,
    onSeek: ((Long) -> Unit)?,
    onCopied: () -> Unit,
    onMakeCard: (index: Int) -> Unit,
    onTapEmpty: () -> Unit,
    ink: Color = Color.White,
    wholeLine: Boolean = false,
    blurOthers: Boolean = false,
    motion: LyricMotionSource? = null,
) {
    if (lines.isEmpty()) {
        Column(
            modifier = Modifier
                .fillMaxSize()
                .pointerInput(Unit) { detectTapGestures(onTap = { onTapEmpty() }) },
            verticalArrangement = Arrangement.Center,
            horizontalAlignment = Alignment.CenterHorizontally,
        ) {
            Text(
                text = "纯音乐或暂无歌词",
                style = MaterialTheme.typography.titleLarge,
                color = Color.White.copy(alpha = 0.80f),
            )
        }
        return
    }

    val current by activeIndex
    val reduce = LocalReduceMotion.current
    var menuFor by remember(lines) { mutableStateOf<Int?>(null) }
    val clipboard = LocalClipboardManager.current
    val light = LocalLightScene.current
    val listState = rememberLazyListState()
    // A programmatic scroll must never start the manual browsing timeout.
    // Everything is sharp while the listener is looking through the list, and for a moment after.
    val dragged by listState.interactionSource.collectIsDraggedAsState()
    var browsing by remember { mutableStateOf(false) }
    LaunchedEffect(dragged) {
        if (dragged) browsing = true else if (browsing) {
            delay(3500)
            browsing = false
        }
    }

    if (motion != null) {
        val align = if (centered) TextAlign.Center else TextAlign.Start
        LyricMotionList(
            lines = lines,
            source = motion,
            list = listState,
            browsing = dragged || browsing,
            displayMode = displayMode,
            main = TextStyle(
                fontSize = ((if (sceneStyle) 20f else 24f) * fontScale).sp,
                lineHeight = ((if (sceneStyle) 28f else 35f) * fontScale).sp,
                fontWeight = if (sceneStyle) FontWeight.ExtraBold else FontWeight.Bold,
                textAlign = align,
            ),
            sub = TextStyle(fontSize = (14f * fontScale).sp, lineHeight = (20f * fontScale).sp, textAlign = align),
            ink = ink,
            shadow = if (sceneStyle) LyricShadow else null,
            centered = centered,
            blurOthers = blurOthers,
            side = if (sceneStyle) 22.dp else 14.dp,
            mask = remember(sceneStyle) { lyricMask(sceneStyle) },
            onLine = {
                browsing = false
                onSeek?.invoke(lines[it].startMs)
            },
            onHold = { menuFor = it },
            onTapEmpty = onTapEmpty,
        )
    } else BoxWithConstraints(Modifier.fillMaxSize()) {
        // Top padding puts the item scrolled to at ~38% height, so the current line sits near the center.
        val leadPadding = maxHeight * if (onSeek == null) 0.15f else 0.38f
        LaunchedEffect(current, dragged, browsing, reduce) {
            if (current >= 0 && !dragged && !browsing) {
                if (reduce) listState.scrollToItem(current) else listState.animateScrollToItem(current)
            }
        }
        LazyColumn(
            state = listState,
            modifier = Modifier
                .fillMaxSize()
                .pointerInput(Unit) { detectTapGestures(onTap = { onTapEmpty() }) }
                .sceneMask(remember(sceneStyle) { lyricMask(sceneStyle) }),
            contentPadding = PaddingValues(
                start = if (sceneStyle) 22.dp else 14.dp,
                end = if (sceneStyle) 22.dp else 14.dp,
                top = leadPadding,
                bottom = maxHeight * 0.5f,
            ),
            verticalArrangement = Arrangement.spacedBy(if (sceneStyle) 10.dp else 20.dp),
        ) {
            itemsIndexed(lines) { index, line ->
                val isActive = index == current
                Column(
                    modifier = Modifier
                        .fillMaxWidth()
                        .clip(RoundedCornerShape(14.dp))
                        .combinedClickable(
                            onClickLabel = if (onSeek == null) "复制或分享这句" else "从这句播放",
                            onLongClickLabel = "复制或分享这句",
                            onLongClick = { menuFor = index },
                        ) {
                            if (onSeek == null) menuFor = index else {
                                browsing = false
                                onSeek(line.startMs)
                            }
                        }
                        .then(
                            if (blurOthers && !isActive && !browsing && current >= 0) {
                                Modifier.blur(lyricBlurRadius(index - current), BlurredEdgeTreatment.Unbounded)
                            } else {
                                Modifier
                            },
                        )
                        .padding(horizontal = 6.dp, vertical = 5.dp),
                    horizontalAlignment = if (centered) Alignment.CenterHorizontally else Alignment.Start,
                ) {
                    val align = if (centered) TextAlign.Center else TextAlign.Start
                    val activeSize = ((if (sceneStyle) 20f else 24f) * fontScale).sp
                    val inactiveSize = (17f * fontScale).sp
                    val activeLineHeight = ((if (sceneStyle) 28f else 35f) * fontScale).sp
                    val inactiveLineHeight = ((if (sceneStyle) 28f else 26f) * fontScale).sp
                    val shadow = if (sceneStyle) LyricShadow else null
                    val activeStyle = TextStyle(
                        fontSize = activeSize,
                        lineHeight = activeLineHeight,
                        fontWeight = if (sceneStyle) FontWeight.ExtraBold else FontWeight.Bold,
                        color = ink,
                        shadow = shadow,
                        textAlign = align,
                    )
                    val primaryText = primaryLyricText(line, displayMode)
                    when {
                        isActive && karaokeApplies(karaoke, displayMode, line) -> {
                            KaraokeLine(
                                line = line,
                                nextStartMs = lines.getOrNull(index + 1)?.startMs,
                                position = smoothPosition,
                                style = activeStyle,
                                intensity = karaoke.intensity,
                                dimAlpha = 0.45f,
                                uniform = lines.size == 1 && line.words.isEmpty(),
                                fadeOutWhenSung = false,
                                centered = centered,
                            )
                        }
                        isActive && !wholeLine && !sceneStyle && line.words.isNotEmpty() &&
                            (displayMode == LyricDisplayMode.ORIGINAL || displayMode == LyricDisplayMode.BILINGUAL) -> {
                            SweptLine(line, smoothPosition, activeStyle, if (ink == Color.White) accentHighlight else ink, lit = ink)
                        }
                        isActive -> Text(primaryText, style = activeStyle)
                        else -> Text(
                            text = primaryText,
                            style = TextStyle(
                                fontSize = inactiveSize,
                                lineHeight = inactiveLineHeight,
                                fontWeight = if (sceneStyle) FontWeight.SemiBold else FontWeight.Normal,
                                color = Color.White.copy(alpha = if (sceneStyle) 0.65f else 0.6f),
                                shadow = shadow,
                                textAlign = align,
                            ),
                        )
                    }
                    if (displayMode == LyricDisplayMode.BILINGUAL) {
                        val sub = line.translation.ifBlank { line.roman }
                        if (sub.isNotBlank()) {
                            Spacer(Modifier.height(4.dp))
                            TranslationText(
                                text = sub,
                                style = TextStyle(
                                    fontSize = if (isActive) (15f * fontScale).sp else (13f * fontScale).sp,
                                    color = if (isActive) ink.copy(alpha = 0.82f) else Color.White.copy(alpha = 0.56f),
                                    shadow = shadow,
                                    textAlign = align,
                                ),
                                light = light && line.translation.isNotBlank(),
                                // As the lines around them: an unsung translation not over its own line.
                                lightAlpha = if (isActive) 0.95f else 0.65f,
                            )
                        }
                    }
                }
            }
        }
    }
    val chosen = menuFor?.let(lines::getOrNull)
    CloudyMenuSheet(expanded = chosen != null, onDismissRequest = { menuFor = null }) {
        CloudyMenuItem("复制这句", CloudyIcons.Copy, onClick = {
            chosen?.let { clipboard.setText(AnnotatedString(shownLyricText(it, displayMode))) }
            menuFor = null
            onCopied()
        })
        if (onSeek != null) CloudyMenuItem("从这句播放", CloudyIcons.Play, onClick = {
            chosen?.let { onSeek(it.startMs) }
            menuFor = null
        })
        CloudyMenuItem("歌词卡片", CloudyIcons.Share, onClick = {
            menuFor?.let(onMakeCard)
            menuFor = null
        })
    }
}

/** What stands under a line; [light]: a translation on a light scene, stronger and over a very light shadow. */
@Composable
private fun TranslationText(
    text: String,
    style: TextStyle,
    light: Boolean,
    lightAlpha: Float,
    maxLines: Int = Int.MAX_VALUE,
    overflow: TextOverflow = TextOverflow.Clip,
) {
    if (!light) return Text(text, style = style, maxLines = maxLines, overflow = overflow)
    var laid by remember { mutableStateOf<TextLayoutResult?>(null) }
    Text(
        text,
        modifier = Modifier.drawBehind { laid?.let { softShadow(it) } },
        style = style.copy(color = style.color.copy(alpha = lightAlpha)),
        maxLines = maxLines,
        overflow = overflow,
        onTextLayout = { laid = it },
    )
}

/** The list fades out at both ends. */
private fun lyricMask(sceneStyle: Boolean): Brush = Brush.verticalGradient(
    0.0f to Color.Transparent,
    (if (sceneStyle) 0.12f else 0.15f) to Color.Black,
    (if (sceneStyle) 0.82f else 0.85f) to Color.Black,
    1.0f to Color.Transparent,
)

/** Further from the line being sung, blurrier; capped so the list does not turn into fog. */
internal fun lyricBlurRadius(distance: Int) = (kotlin.math.abs(distance).coerceAtMost(3) * 0.9f + 0.6f).dp

/** Text of a line as the lists show it: with its translation in 双语. */
internal fun shownLyricText(line: LyricLine, mode: LyricDisplayMode): String = listOf(
    primaryLyricText(line, mode),
    if (mode == LyricDisplayMode.BILINGUAL) line.translation.ifBlank { line.roman } else "",
).filter { it.isNotBlank() }.joinToString("\n")

/** Swiping the stage changes the song, except over the open lyrics, where a slanted scroll must not. */
internal fun stageSwipeSkips(enabled: Boolean, lyricsOpen: Boolean): Boolean = enabled && !lyricsOpen

/** Player time labels follow the mock (1:16 / 4:12); hours only when needed. */
internal fun formatPlayerTime(ms: Long): String {
    val total = (ms / 1000L).coerceAtLeast(0L)
    val h = total / 3600L
    val m = (total % 3600L) / 60L
    val sec = total % 60L
    return if (h > 0) "%d:%02d:%02d".format(h, m, sec) else "%d:%02d".format(m, sec)
}
