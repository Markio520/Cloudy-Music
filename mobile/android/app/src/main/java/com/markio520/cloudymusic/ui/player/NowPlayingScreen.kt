package com.markio520.cloudymusic.ui.player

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
import androidx.compose.ui.semantics.contentDescription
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
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.LocalTextStyle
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
import androidx.compose.runtime.withFrameNanos
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.BlurredEdgeTreatment
import androidx.compose.ui.draw.drawWithCache
import androidx.compose.ui.draw.alpha
import androidx.compose.ui.draw.blur
import androidx.compose.foundation.interaction.collectIsDraggedAsState
import androidx.compose.ui.draw.clip
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Rect
import androidx.compose.ui.graphics.BlendMode
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.Paint
import androidx.compose.ui.graphics.Shadow
import androidx.compose.ui.graphics.StrokeCap
import androidx.compose.ui.graphics.TransformOrigin
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.graphics.drawscope.translate
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.graphics.layer.drawLayer
import androidx.compose.ui.graphics.lerp
import androidx.compose.ui.graphics.nativeCanvas
import androidx.compose.ui.graphics.rememberGraphicsLayer
import androidx.compose.ui.text.drawText
import androidx.compose.ui.unit.IntSize
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import kotlinx.coroutines.flow.StateFlow
import androidx.compose.ui.hapticfeedback.HapticFeedbackType
import androidx.compose.ui.input.pointer.pointerInput
import com.markio520.cloudymusic.ui.components.Motion
import com.markio520.cloudymusic.ui.components.LocalReduceMotion
import com.markio520.cloudymusic.ui.components.stillDecor
import com.markio520.cloudymusic.ui.components.heartBounce
import com.markio520.cloudymusic.ui.components.pressScale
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
import com.markio520.cloudymusic.playback.SleepTimerState
import com.markio520.cloudymusic.playback.badgeText
import com.markio520.cloudymusic.ui.components.CloudyMenuItem
import com.markio520.cloudymusic.ui.components.CloudyMenuSheet
import com.markio520.cloudymusic.ui.components.CloudyScrubBar
import com.markio520.cloudymusic.ui.components.sideInsets
import com.markio520.cloudymusic.ui.theme.AmbientPalette
import com.markio520.cloudymusic.ui.theme.CloudyCorners
import com.markio520.cloudymusic.ui.theme.CloudyTheme
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch

/** White lyric ink on scenes: soft wide shadow plus a tight one (mock: 0 2 16 .45, 0 1 3 .3). */
private val LyricShadow = Shadow(Color(0x73000000), Offset(0f, 4f), 22f)
// Light-scene translations already have a tight glyph shadow. Keep the wider layer faint
// so wrapped rows do not collect a dark band behind the translation.
private val LightLyricShadow = Shadow(Color(0x24000000), Offset(0f, 2f), 10f)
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
 * - 私人 FM replaces mode with 不喜欢 and adds 下载 to the quick actions.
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
    onTogglePlay: () -> Unit,
    onNext: () -> Unit,
    onPrevious: (bySwipe: Boolean) -> Unit,
    onSeek: (Long) -> Unit,
    onCyclePlayMode: () -> Unit,
    onToggleFavorite: (TrackItem) -> Unit,
    onAddToPlaylist: (TrackItem) -> Unit,
    lyricsPrefs: com.markio520.cloudymusic.model.LyricsUserPrefs = com.markio520.cloudymusic.model.LyricsUserPrefs(),
    onOpenMore: (PlayerMoreSubPanel) -> Unit = {},
    bufferedPosition: () -> Long = { playback.bufferedPositionMs },
    onFmDislike: (TrackItem) -> Unit = {},
    onRetryPlayback: () -> Unit = {},
    onDismissError: () -> Unit = {},
    sceneSource: com.markio520.cloudymusic.data.scene.SceneSource? = null,
    sceneDynamic: Boolean = false,
    isPrivateFm: Boolean = false,
    isDownloaded: Boolean = false,
    onDownload: (TrackItem) -> Unit = {},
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
    sleepTimer: SleepTimerState = SleepTimerState(),
    /** Live sleep timer stream; when provided, only the top-bar badge subscribes so 1Hz ticks do not recompose the player. */
    sleepTimerFlow: StateFlow<SleepTimerState>? = null,
) {
    val track = playback.currentTrack ?: return
    // Lyrics open: 沉浸场景 shows the full list over the scene (09); 黑胶 temporarily switches to 流光.
    var lyricsOpen by remember(defaultStage) { mutableStateOf(false) }
    var controlsHidden by remember { mutableStateOf(false) }
    val sceneStage = defaultStage == PlayerStageStyle.SCENE
    val stageStyle = if (lyricsOpen && !sceneStage) PlayerStageStyle.LYRICS else defaultStage
    val window = androidx.compose.ui.platform.LocalConfiguration.current
    val short = window.screenHeightDp < 460
    val twoColumns = playerUsesTwoColumns(window.screenWidthDp, window.screenHeightDp)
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
    val dragOffsetX = remember(stageStyle, lyricsOpen, swipeToSkip) { Animatable(0f) }
    val currentSong by rememberUpdatedState(track.identityKey)
    val expansion = LocalPlayerExpansion.current
    val contentFade = Modifier.graphicsLayer { alpha = PlayerMotionMath.contentAlpha(expansion.progress()) }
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
    val jumpPlay: (Long) -> Unit = { time ->
        onSeek(time)
        if (!playback.isPlaying && !playback.isActive) onTogglePlay()
    }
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
        Box(Modifier.fillMaxSize().graphicsLayer { alpha = expansion.progress() }.background(smoothAmbient.deepBase)) {
            if (sceneStage && sceneSource != null) {
                com.markio520.cloudymusic.ui.components.SceneBackground(
                    source = sceneSource,
                    mode = com.markio520.cloudymusic.ui.components.SceneMode.PLAYER,
                    dark = true,
                    dynamic = sceneDynamic,
                    onLightScene = { lightPicture = it },
                )
            } else {
                // Keep the lead-in steady until the adjusted lyric clock reaches zero.
                val clock by rememberUpdatedState(position)
                val beforeLyrics by remember(offset, lines.isEmpty()) {
                    derivedStateOf { lines.isNotEmpty() && offset < 0 && clock() + offset < 0 }
                }
                AmbientGlowCanvas(ambient = smoothAmbient, isScene = sceneStage, paused = !playback.isPlaying || beforeLyrics)
            }
            if (veilAlpha > 0f) {
                Box(Modifier.fillMaxSize().alpha(veilAlpha).background(FullLyricsVeil))
            }
        }
        // Lyrics and scene stages have no permanent disc. Crossfade it into their content.
        val transitioning by remember(expansion) { derivedStateOf { expansion.progress() < 1f } }
        if (transitioning && stageStyle != PlayerStageStyle.VINYL && expansion.source != null) {
            com.markio520.cloudymusic.ui.components.CoverArt(
                coverUri = track.coverUri,
                size = 220.dp,
                cornerRadius = 110.dp,
                seed = track.identityKey,
                modifier = Modifier.align(Alignment.Center).playerCoverMotion(transient = true),
            )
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
                sleepTimer = sleepTimer,
                sleepTimerFlow = sleepTimerFlow,
                onSleepTimer = { onOpenMore(PlayerMoreSubPanel.SLEEP_TIMER) },
                onSongMenu = { songMenu = true },
            )
            CloudyMenuSheet(expanded = songMenu, onDismissRequest = { songMenu = false }, title = "歌曲操作") {
                fun pick(open: (TrackItem) -> Unit) {
                    songMenu = false
                    open(track)
                }
                if (track.artist.isNotBlank()) {
                    CloudyMenuItem("歌手：${track.artist}", CloudyIcons.Mine, onClick = { pick(onOpenArtist) })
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
                    .then(if (stageStyle == PlayerStageStyle.VINYL) Modifier else contentFade)
                    .graphicsLayer { clip = dragOffsetX.value != 0f }
                    .pointerInput(Unit) { detectTapGestures(onTap = { toggleControls() }) }
                    .pointerInput(dragOffsetX) {
                        detectStageSwipe(
                            enabled = stageSwipeSkips(swipeToSkip, lyricsOpen),
                            offset = dragOffsetX,
                            currentSong = { currentSong },
                            reduceMotion = { snapBack },
                            onSkip = { forward -> if (forward) nextSong() else previousSong(true) },
                        )
                    },
            ) {
                PlayerStage(track.identityKey, stageStyle, lyricsOpen && sceneStage, { dragOffsetX.value }) { style, sceneLyrics ->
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
                                lyricOffsetMs = offset,
                                onJumpPlay = jumpPlay,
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
                                                .then(contentFade)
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
                                lyricOffsetMs = offset,
                                onJumpPlay = jumpPlay,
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
            Column(contentFade) {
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
                isPlaying = playback.isPlaying || playback.isActive,
                isBuffering = playback.isBuffering,
                buffered = { (bufferedPosition().toFloat() / effectiveDuration).coerceIn(0f, 1f) },
                scrubPreview = {
                    if (!isScrubbing || plain) null else {
                        val time = (scrubPosition.toDouble() * effectiveDuration).toLong()
                        lines.getOrNull(lyricIndexAt(lines, time + offset))?.let { primaryLyricText(it, lyricsPrefs.displayMode) }
                    }
                },
                scrubbing = isScrubbing,
                onFmDislike = { onFmDislike(track) },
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
                onToggleFavorite = {
                    haptics.performHapticFeedback(HapticFeedbackType.TextHandleMove)
                    onToggleFavorite(track)
                },
                onOpenQueue = { onQueueChange(true) },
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
        if (twoColumns) {
            Row(content.padding(horizontal = 10.dp), verticalAlignment = Alignment.CenterVertically) {
                Box(Modifier.weight(0.46f)) { stage() }
                Column(Modifier.weight(0.54f).verticalScroll(rememberScrollState()), verticalArrangement = Arrangement.Center) {
                    Column(contentFade) { topBar() }
                    Spacer(Modifier.height(8.dp))
                    bottom()
                }
            }
        } else {
            Column(content) {
                Column(contentFade) { topBar() }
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
    swipeOffset: () -> Float,
    content: @Composable (PlayerStageStyle, Boolean) -> Unit,
) {
    val reduce = LocalReduceMotion.current
    val expansion = LocalPlayerExpansion.current
    // During expansion the artwork can lie outside this stage. Avoid clipping it in a faded layer.
    val entrance = remember(songKey, reduce) { Animatable(if (reduce || expansion.progress() < 1f) 1f else 0f) }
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
                translationX = swipeOffset()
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
        ) { Text(text, style = LocalTextStyle.current.copy(fontFeatureSettings = "tnum"), fontSize = 14.sp, fontWeight = FontWeight.SemiBold, color = Color.White, maxLines = 1) }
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
    sleepTimer: SleepTimerState,
    sleepTimerFlow: StateFlow<SleepTimerState>? = null,
    onSleepTimer: () -> Unit,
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
        SleepTimerBadge(
            sleepTimer = sleepTimer,
            sleepTimerFlow = sleepTimerFlow,
            chromeAlpha = chromeAlpha,
            onSleepTimer = onSleepTimer,
        )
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
private fun SleepTimerBadge(
    sleepTimer: SleepTimerState,
    sleepTimerFlow: StateFlow<SleepTimerState>?,
    chromeAlpha: Float,
    onSleepTimer: () -> Unit,
) {
    val activeTimer = sleepTimerFlow?.collectAsStateWithLifecycle()?.value ?: sleepTimer
    if (activeTimer.active) {
        Row(
            Modifier.alpha(chromeAlpha).clip(CircleShape).background(Color.Black.copy(alpha = 0.42f))
                .clickable(enabled = chromeAlpha > 0.5f, onClickLabel = "调整睡眠定时", onClick = onSleepTimer)
                .padding(horizontal = 9.dp, vertical = 6.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(4.dp),
        ) {
            Icon(CloudyIcons.Timer, "睡眠定时", tint = Color.White, modifier = Modifier.size(15.dp))
            Text(activeTimer.badgeText(), color = Color.White, fontSize = 12.sp, maxLines = 1)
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

/** Compact actions above a shared seek and transport row. Extended settings live in 更多. */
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
    isBuffering: Boolean,
    buffered: () -> Float,
    scrubbing: Boolean,
    scrubPreview: () -> String?,
    onFmDislike: () -> Unit,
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
    onDownload: () -> Unit,
    onTogglePlay: () -> Unit,
    onNext: () -> Unit,
    onPrevious: () -> Unit,
) {
    val soft = Color.White.copy(alpha = 0.88f)
    val timeStyle = MaterialTheme.typography.labelMedium.copy(
        fontSize = 11.5.sp, fontWeight = FontWeight.Normal, lineHeight = TextUnit.Unspecified,
        color = soft, fontFeatureSettings = "tnum",
    )
    val elapsed by remember(positionText) { derivedStateOf(positionText) }
    Column(modifier.fillMaxWidth().padding(horizontal = 16.dp).padding(bottom = if (short) 0.dp else 36.dp)) {
        // Reuse the space above the slider while dragging so the thumb never obscures the preview.
        Box(Modifier.fillMaxWidth().height(48.dp)) {
            if (scrubbing) {
                Row(
                    Modifier.align(androidx.compose.ui.BiasAlignment(fraction() * 2f - 1f, 0f))
                        .background(Color(0xD91C1C22), CircleShape).padding(horizontal = 14.dp, vertical = 6.dp),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    Text(elapsed, style = timeStyle, color = Color.White, fontWeight = FontWeight.Bold, maxLines = 1)
                    scrubPreview()?.takeIf { it.isNotBlank() }?.let {
                        Text(it, Modifier.padding(start = 10.dp), color = Color.White, fontSize = 13.sp,
                            maxLines = 1, overflow = TextOverflow.Ellipsis)
                    }
                }
            } else {
                Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(2.dp)) {
                    if (isPrivateFm) {
                        BarIcon(CloudyIcons.Dislike, "不喜欢这首", soft, enabled, onFmDislike)
                    } else {
                        Box(
                            Modifier.size(48.dp).clip(CircleShape).combinedClickable(
                                enabled = enabled, onClickLabel = "切换播放模式", onLongClickLabel = "选择播放模式",
                                onClick = onCyclePlayMode, onLongClick = onOpenPlayModePanel,
                            ),
                            contentAlignment = Alignment.Center,
                        ) {
                            Icon(playModeIcon, "播放模式：$playModeLabel", tint = soft, modifier = Modifier.size(20.dp))
                        }
                    }
                    BarIcon(CloudyIcons.PlaylistAdd, "加到歌单", soft, enabled, onAddToPlaylist)
                    Spacer(Modifier.weight(1f))
                    if (isPrivateFm) {
                        BarIcon(
                            if (isDownloaded) CloudyIcons.CheckCircle else CloudyIcons.Download,
                            if (isDownloaded) "已下载" else "下载", soft, enabled, onDownload,
                        )
                    }
                    FavoriteButton(songKey, isFavorite, enabled, onToggleFavorite)
                    BarIcon(CloudyIcons.Playlist, "播放队列", soft, enabled, onOpenQueue)
                }
            }
        }
        val progress: @Composable androidx.compose.foundation.layout.RowScope.() -> Unit = {
            Text(elapsed, style = timeStyle, modifier = Modifier.widthIn(min = 30.dp), maxLines = 1, softWrap = false)
            key(songKey) {
                CloudyScrubBar(
                    value = fraction, buffered = buffered,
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
            BarIcon(CloudyIcons.Previous, "上一首", Color.White, enabled, onPrevious)
            PlayButton(enabled, isPlaying, isBuffering, onTogglePlay)
            BarIcon(CloudyIcons.Next, "下一首", Color.White, enabled, onNext)
        }
        BoxWithConstraints(Modifier.fillMaxWidth()) {
            // Reserve a usable 48dp track plus its padding and the gap before the three buttons.
            val clocks = (if (durationText.length >= 7) 118.dp else 72.dp) * LocalDensity.current.fontScale
            if (maxWidth < 144.dp + clocks + 76.dp) {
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
private fun PlayButton(
    enabled: Boolean, playing: Boolean, buffering: Boolean, onClick: () -> Unit,
) {
    val quiet = stillDecor()
    Box(
        Modifier.size(48.dp).pressScale(enabled).clip(CircleShape)
            .clickable(enabled = enabled, role = androidx.compose.ui.semantics.Role.Button, onClick = onClick)
            .semantics { contentDescription = if (playing) "暂停" else "播放" },
        contentAlignment = Alignment.Center,
    ) {
        androidx.compose.animation.Crossfade(playing, animationSpec = tween(if (quiet) 0 else 155), label = "transport") {
            Icon(
                if (it) CloudyIcons.Pause else CloudyIcons.Play, null,
                Modifier.size(28.dp).offset(x = if (it) 0.dp else (-2).dp), tint = Color.White,
            )
        }
        if (buffering) {
            val ring = Modifier.fillMaxSize().padding(3.dp).semantics { contentDescription = "正在缓冲" }
            if (quiet) {
                Canvas(ring) {
                    repeat(12) { i ->
                        drawArc(
                            Color.White, i * 30f, 17f, false,
                            alpha = (i + 1) / 12f, style = Stroke(2.dp.toPx()),
                        )
                    }
                }
            } else {
                androidx.compose.material3.CircularProgressIndicator(modifier = ring, color = Color.White, strokeWidth = 2.dp)
            }
        }
    }
}

@Composable
private fun FavoriteButton(songKey: String, favorite: Boolean, enabled: Boolean, onClick: () -> Unit) {
    val burst = remember(songKey) { Animatable(1f) }
    val quiet = stillDecor()
    val scope = rememberCoroutineScope()
    val pink = Color(0xFFFF6B72)
    Box(Modifier.drawBehind {
        val p = burst.value
        if (p < 1f && !quiet) {
            drawCircle(pink, (10 + p * 12).dp.toPx(), alpha = 1f - p, style = Stroke(1.dp.toPx()))
            repeat(8) { i ->
                val a = i * Math.PI / 4
                val r = (12 + (if (i % 2 == 0) 12 else 9) * p).dp.toPx()
                drawCircle(
                    pink, (2 - p).dp.toPx(), center + Offset(kotlin.math.cos(a).toFloat(), kotlin.math.sin(a).toFloat()) * r,
                    alpha = 1f - p,
                )
            }
        }
    }) {
        IconButton(
            onClick = {
                if (!favorite && !quiet) scope.launch {
                    burst.snapTo(0f)
                    burst.animateTo(1f, tween(440))
                }
                onClick()
            },
            enabled = enabled, modifier = Modifier.size(48.dp),
        ) {
            Icon(
                if (favorite) CloudyIcons.HeartFilled else CloudyIcons.Heart,
                if (favorite) "取消喜欢" else "喜欢", Modifier.heartBounce(favorite, songKey).size(23.dp),
                tint = if (favorite) pink else Color.White,
            )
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
) {
    IconButton(onClick = onClick, enabled = enabled, modifier = Modifier.size(48.dp)) {
        Icon(icon, description, tint = tint, modifier = Modifier.size(20.dp))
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
    val screenHeight = androidx.compose.ui.platform.LocalConfiguration.current.screenHeightDp.dp
    val anchor = with(LocalDensity.current) { (screenHeight * if (compact) 0.035f else 0.145f).roundToPx() }
    Column(
        modifier = Modifier
            // Anchor the text within the stage but keep its click target limited to the lyrics.
            .fillMaxSize()
            .wrapContentHeight(Alignment.Vertical { size, space -> anchor.coerceAtMost((space - size).coerceAtLeast(0)) })
            .padding(horizontal = 28.dp)
            .clickable(interactionSource = noTap, indication = null, onClickLabel = "展开歌词", onClick = onOpenLyrics),
    ) {
        when {
            lines.isEmpty() -> {
                Text("纯音乐或暂无歌词", style = subStyle)
            }
            motion != null -> LyricMotionHeadline(
                lines, motion, displayMode,
                main = mainStyle.copy(shadow = null), sub = subStyle.copy(shadow = null), ink = ink,
                shadow = if (light) LightLyricShadow else LyricShadow,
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
private fun AmbientGlowCanvas(ambient: AmbientPalette, isScene: Boolean, paused: Boolean) {
    val quiet = stillDecor() || paused
    val phase = remember { mutableFloatStateOf(0f) }
    LaunchedEffect(quiet) {
        if (quiet) return@LaunchedEffect
        var previous = withFrameNanos { it }
        while (true) {
            // A slow 24 s cycle needs only a fraction of the display refresh rate.
            delay(64)
            val now = withFrameNanos { it }
            val elapsed = (now - previous).coerceIn(0L, 150_000_000L)
            phase.floatValue = (phase.floatValue + elapsed / 24_000_000_000f) % 1f
            previous = now
        }
    }
    Box(Modifier.fillMaxSize().drawWithCache {
        val backdrop = Brush.verticalGradient(
            0f to ambient.primaryGlow,
            (if (isScene) 0.66f else 0.5f) to ambient.secondaryGlow,
            1f to ambient.deepBase,
        )
        val radius = size.minDimension.coerceAtLeast(1f) * 0.88f
        fun glow(color: Color) = Brush.radialGradient(
            listOf(color, color.copy(alpha = 0f)), center = Offset(size.width / 2f, size.height / 2f), radius = radius,
        )
        val first = glow(lerp(ambient.primaryGlow, Color.White, 0.12f))
        val second = glow(ambient.secondaryGlow)
        onDrawBehind {
            drawRect(backdrop)
            val radians = phase.floatValue * 6.2831855f
            val x = kotlin.math.cos(radians)
            val y = kotlin.math.sin(radians)
            translate(size.width * (-0.23f + x * 0.18f), size.height * (-0.24f + y * 0.1f)) {
                drawCircle(first, radius, alpha = 0.55f + y * 0.18f)
            }
            translate(size.width * (0.22f - y * 0.15f), size.height * (0.15f - x * 0.12f)) {
                drawCircle(second, radius, alpha = 0.6f - x * 0.2f)
            }
        }
    })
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

    val quiet = stillDecor()
    val discScale by animateFloatAsState(
        targetValue = if (isPlaying) 1f else 0.958f,
        animationSpec = Motion.tween(if (quiet) 0 else Motion.PLAYER),
        label = "discScale",
    )
    val tonearmAngle by animateFloatAsState(
        // At -30° the tip is on the grooves, outside the artwork. Park beyond the rim.
        targetValue = if (isPlaying) -30f else -49f,
        animationSpec = tween(durationMillis = if (quiet) 0 else 420, easing = FastOutSlowInEasing),
        label = "tonearm",
    )

    androidx.compose.foundation.layout.BoxWithConstraints(
        modifier = Modifier.fillMaxWidth().clickable(onClickLabel = "展开歌词", onClick = onTap),
        contentAlignment = Alignment.Center,
    ) {
        val diameter = minOf(maxWidth, maxHeight, 282.dp)
        Box(Modifier.size(diameter).playerCoverMotion(), contentAlignment = Alignment.Center) {
            Box(
                modifier = Modifier
                    .fillMaxSize()
                    .graphicsLayer {
                        scaleX = discScale
                        scaleY = discScale
                        shape = CircleShape
                        shadowElevation = 12.dp.toPx()
                    }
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
                    Spacer(
                        modifier = Modifier.fillMaxSize().drawWithCache {
                            val r = size.minDimension / 2f
                            if (r <= 0f) return@drawWithCache onDrawBehind {}
                            val discBrush = Brush.radialGradient(
                                colors = listOf(Color(0xFF1F222C), Color(0xFF0E1016), Color(0xFF191C24), Color(0xFF0B0C10)),
                                radius = r,
                            )
                            val majorGrooveColor = Color.White.copy(alpha = 0.105f)
                            val minorGrooveColor = Color.White.copy(alpha = 0.045f)
                            val grooveStroke = Stroke(width = r * 0.0035f)
                            val innerDarkStroke = Stroke(r * 0.024f)
                            val innerLightStroke = Stroke(r * 0.004f)
                            val outerLightStroke = Stroke(r * 0.006f)
                            onDrawBehind {
                                drawCircle(brush = discBrush)
                                for (step in 0..35) {
                                    val grooveR = r * (0.65f + step * 0.0093f)
                                    drawCircle(
                                        color = if (step % 7 == 0) majorGrooveColor else minorGrooveColor,
                                        radius = grooveR,
                                        style = grooveStroke,
                                    )
                                }
                                drawCircle(Color(0xFF07080B), r * 0.628f, style = innerDarkStroke)
                                drawCircle(Color(0x33FFFFFF), r * 0.638f, style = innerLightStroke)
                                drawCircle(Color(0x33FFFFFF), r * 0.991f, style = outerLightStroke)
                            }
                        },
                    )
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
                                imageVector = CloudyIcons.Note,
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
                // The room light stays fixed while the record turns beneath it.
                Spacer(
                    Modifier.size(diameter * .936f).drawWithCache {
                        val r = size.minDimension / 2f
                        if (r <= 0f) return@drawWithCache onDrawBehind {}
                        val reflection = Brush.sweepGradient(
                            0f to Color.Transparent,
                            0.06f to Color.Transparent,
                            0.14f to Color(0x33EBF3FF),
                            0.17f to Color(0x13DCE6F4),
                            0.25f to Color.Transparent,
                            0.54f to Color.Transparent,
                            0.63f to Color(0x28EBF3FF),
                            0.70f to Color.Transparent,
                            1f to Color.Transparent,
                        )
                        val wideStroke = Stroke(r * 0.376f)
                        val thinStroke = Stroke(r * 0.018f)
                        onDrawBehind {
                            drawCircle(reflection, r * 0.808f, style = wideStroke)
                            drawCircle(reflection, r * 0.617f, style = thinStroke)
                        }
                    },
                )
            }

            // Metallic Tonearm overlay with top-right mechanical pivot
            Spacer(
                modifier = Modifier
                    .align(Alignment.TopEnd)
                    .padding(end = diameter * .06f)
                    .size(diameter * .39f, diameter * .50f)
                    .graphicsLayer {
                        transformOrigin = TransformOrigin(0.72f, 0.12f)
                        rotationZ = tonearmAngle
                    }
                    .drawWithCache {
                        val pivot = Offset(size.width * 0.72f, size.height * .12f)
                        val elbow = Offset(size.width * 0.48f, size.height * 0.62f)
                        val stylus = Offset(size.width * 0.24f, size.height * 0.86f)
                        val unit = size.width / 105f
                        if (unit <= 0f) return@drawWithCache onDrawBehind {}
                        val cartridge = stylus + (elbow - stylus) * 0.39f
                        val steel = listOf(Color(0xFF646D80), Color(0xFFF9FCFF), Color(0xFFBDC7D4), Color(0xFF586173))
                        fun armBrush(start: Offset, end: Offset, width: Float): Brush {
                            val axis = end - start
                            val edge = Offset(axis.y, -axis.x) * (width / (2f * axis.getDistance()))
                            return Brush.linearGradient(steel, start - edge, start + edge)
                        }
                        val upperArmBrush = armBrush(pivot, elbow, 6f * unit)
                        val lowerArmBrush = armBrush(elbow, cartridge, 5f * unit)
                        val headArmBrush = armBrush(cartridge, stylus, 8f * unit)
                        val rim = Offset(11f, 9f) * unit
                        val pivotOuterBrush = Brush.linearGradient(steel, pivot - rim, pivot + rim)
                        val pivotInnerBrush = Brush.linearGradient(steel, pivot + rim, pivot - rim)
                        val shadowColor = Color(0x17000000)
                        onDrawBehind {
                            // Feather the contact shadow with increasingly narrow translucent strokes.
                            translate(0.5f * unit, 3.5f * unit) {
                                for (spread in 0..3) {
                                    val width = (7f + spread * 2.4f) * unit
                                    drawLine(shadowColor, pivot, elbow, width, StrokeCap.Round)
                                    drawLine(shadowColor, elbow, stylus, width, StrokeCap.Round)
                                    drawLine(shadowColor, cartridge, stylus, width + 4f * unit, StrokeCap.Round)
                                    drawCircle(shadowColor, (14f + spread) * unit, pivot)
                                }
                            }
                            drawLine(upperArmBrush, pivot, elbow, 6f * unit, StrokeCap.Round)
                            drawLine(lowerArmBrush, elbow, cartridge, 5f * unit, StrokeCap.Round)
                            drawLine(Color(0xFF161A23), cartridge, stylus, 11f * unit, StrokeCap.Round)
                            drawLine(headArmBrush, cartridge, stylus, 8f * unit, StrokeCap.Round)
                            drawCircle(Color(0xFF303747), 3f * unit, stylus)
                            drawCircle(Color(0xFFFFD39A), 1.4f * unit, stylus)
                            drawCircle(Color(0xFF111620), 14.5f * unit, pivot)
                            drawCircle(pivotOuterBrush, 13f * unit, pivot)
                            drawCircle(Color(0xFF343947), 8f * unit, pivot)
                            drawCircle(pivotInnerBrush, 5f * unit, pivot)
                            drawCircle(Color(0xFF252730), 1.5f * unit, pivot)
                        }
                    },
            )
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
    lyricOffsetMs: Long,
    onJumpPlay: (Long) -> Unit,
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
    var browsing by remember(lines) { mutableStateOf(false) }
    val scrolling = listState.isScrollInProgress
    LaunchedEffect(dragged, scrolling, browsing) {
        if (dragged) browsing = true else if (browsing && !scrolling) {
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
            shadow = if (!sceneStyle) null else if (light) LightLyricShadow else LyricShadow,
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
            itemsIndexed(lines, key = { index, line -> "${line.startMs}_$index" }) { index, line ->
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
    if (onSeek != null && (dragged || browsing) && menuFor == null) {
        LyricCrosshair(listState, lines, lyricOffsetMs) {
            browsing = false
            onJumpPlay(it)
        }
    }
    val chosen = menuFor?.let(lines::getOrNull)
    CloudyMenuSheet(expanded = chosen != null, onDismissRequest = { menuFor = null }, title = "歌词操作") {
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

// Both list renderers include their leading padding in the viewport coordinates.
// A multi-line item containing the guide wins even when a short neighbour's centre is closer.
internal fun lyricGuideDistance(viewStart: Int, viewEnd: Int, top: Int, size: Int): Int {
    val center = (viewStart + viewEnd) / 2
    return maxOf(top - center, center - (top + size), 0)
}

internal fun lyricJumpTime(startMs: Long, offsetMs: Long): Long = (startMs - offsetMs).coerceAtLeast(0L)

@Composable
private fun LyricCrosshair(
    list: androidx.compose.foundation.lazy.LazyListState,
    lines: List<LyricLine>,
    offsetMs: Long,
    onJump: (Long) -> Unit,
) {
    val target by remember(list, lines, offsetMs) {
        derivedStateOf {
            val info = list.layoutInfo
            info.visibleItemsInfo.asSequence()
                .filter { it.size > 0 && lines.getOrNull(it.index)?.text?.isNotBlank() == true }
                .minByOrNull { lyricGuideDistance(info.viewportStartOffset, info.viewportEndOffset, it.offset, it.size) }
                ?.let { lyricJumpTime(lines[it.index].startMs, offsetMs) }
        }
    }
    val time = target ?: return
    val label = formatPlayerTime(time)
    Box(Modifier.fillMaxSize(), contentAlignment = Alignment.Center) {
        Row(
            Modifier.fillMaxWidth().padding(horizontal = 6.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Text(
                label,
                style = LocalTextStyle.current.copy(fontFeatureSettings = "tnum"),
                modifier = Modifier.clip(CircleShape).background(Color.Black.copy(alpha = 0.66f))
                    .padding(horizontal = 8.dp, vertical = 4.dp),
                color = Color.White, fontSize = 12.sp, maxLines = 1,
            )
            Spacer(Modifier.weight(1f).height(1.dp).background(Color.White.copy(alpha = 0.42f)))
            IconButton(
                onClick = { onJump(time) },
                modifier = Modifier.size(48.dp).background(Color.Black.copy(alpha = 0.66f), CircleShape),
            ) {
                Icon(CloudyIcons.Play, contentDescription = "跳转至 $label 播放", tint = Color.White)
            }
        }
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
    val shadowLayer = rememberGraphicsLayer()
    Text(
        text,
        modifier = Modifier.drawWithCache {
            val layout = laid
            val reachPx = kotlin.math.ceil(8.dp.toPx()).toInt()
            val hasShadow = layout != null && layout.size.width > 0 && layout.size.height > 0
            val layerPaint = if (hasShadow) Paint() else null
            val shadow = if (hasShadow) Shadow(Color.Black.copy(alpha = 0.5f), Offset.Zero, 3.dp.toPx()) else null
            val softwareBounds = if (hasShadow) Rect(-reachPx.toFloat(), -reachPx.toFloat(), size.width + reachPx, size.height + reachPx) else null
            if (hasShadow) {
                val layerW = layout!!.size.width + reachPx * 2
                val layerH = layout.size.height + reachPx * 2
                val bounds = Rect(0f, 0f, layerW.toFloat(), layerH.toFloat())
                val offset = Offset(reachPx.toFloat(), reachPx.toFloat())
                shadowLayer.record(size = IntSize(layerW, layerH)) {
                    val canvas = drawContext.canvas
                    canvas.saveLayer(bounds, layerPaint!!)
                    drawText(layout, Color.Black, offset, shadow = shadow!!)
                    drawText(layout, Color.Black, offset, shadow = Shadow.None, blendMode = BlendMode.DstOut)
                    canvas.restore()
                }
            }
            onDrawBehind {
                if (hasShadow) {
                    val canvas = drawContext.canvas
                    if (canvas.nativeCanvas.isHardwareAccelerated) {
                        translate(-reachPx.toFloat(), -reachPx.toFloat()) {
                            drawLayer(shadowLayer)
                        }
                    } else {
                        canvas.saveLayer(softwareBounds!!, layerPaint!!)
                        drawText(layout!!, Color.Black, shadow = shadow!!)
                        drawText(layout, Color.Black, shadow = Shadow.None, blendMode = BlendMode.DstOut)
                        canvas.restore()
                    }
                }
            }
        },
        style = style.copy(color = style.color.copy(alpha = lightAlpha), shadow = LightLyricShadow),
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

internal fun playerUsesTwoColumns(widthDp: Int, heightDp: Int): Boolean =
    widthDp >= 720 || (widthDp >= 480 && widthDp > heightDp)

/** Player time labels follow the mock (1:16 / 4:12); hours only when needed. */
internal fun formatPlayerTime(ms: Long): String {
    val total = (ms / 1000L).coerceAtLeast(0L)
    val h = total / 3600L
    val m = (total % 3600L) / 60L
    val sec = total % 60L
    return if (h > 0) "%d:%02d:%02d".format(h, m, sec) else "%d:%02d".format(m, sec)
}
