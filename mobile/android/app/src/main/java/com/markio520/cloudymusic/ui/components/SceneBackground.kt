package com.markio520.cloudymusic.ui.components

import android.app.ActivityManager
import android.content.Context
import android.graphics.Bitmap
import android.graphics.BitmapFactory
import android.graphics.drawable.BitmapDrawable
import android.os.Build
import android.provider.Settings
import android.util.LruCache
import androidx.compose.animation.Crossfade
import androidx.compose.animation.core.LinearEasing
import androidx.compose.animation.core.RepeatMode
import androidx.compose.animation.core.animateFloat
import androidx.compose.animation.core.infiniteRepeatable
import androidx.compose.animation.core.rememberInfiniteTransition
import androidx.compose.animation.core.tween
import androidx.compose.foundation.Image
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.runtime.Composable
import androidx.compose.runtime.Immutable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.compose.runtime.remember
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.drawWithContent
import androidx.compose.ui.graphics.BlendMode
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.ColorFilter
import androidx.compose.ui.graphics.ColorMatrix
import androidx.compose.ui.graphics.CompositingStrategy
import androidx.compose.ui.graphics.FilterQuality
import androidx.compose.ui.graphics.ImageBitmap
import androidx.compose.ui.graphics.asAndroidBitmap
import androidx.compose.ui.graphics.asImageBitmap
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.graphics.nativeCanvas
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.layout.ScaleFactor
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.unit.dp
import coil.imageLoader
import coil.request.ImageRequest
import coil.request.SuccessResult
import coil.size.Precision
import coil.size.Scale
import com.markio520.cloudymusic.data.scene.BuiltinScenes
import com.markio520.cloudymusic.data.scene.SceneSource
import kotlin.math.max
import kotlin.math.roundToInt
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.currentCoroutineContext
import kotlinx.coroutines.ensureActive
import kotlinx.coroutines.withContext

enum class SceneMode { HOME, PLAYER }

/**
 * Full-screen scene image shared by 首页 and the 沉浸场景 player.
 *
 * - HOME (design HB1/HB2): the top ~28% stays sharp; below it two blurred copies (9dp, then 26dp
 *   with saturation 1.3, muted in light mode) fade in through long smoothstep masks, so there is no seam where the blur
 *   starts. A faint shade sits behind the 每日推荐 line and a frosted light/dark wash covers the
 *   lower part. Dark mode dims every layer evenly ([BlurMath.DARK_DIM]) so the photo keeps its hue.
 * - PLAYER: image + black gradient; a followed cover is fully blurred (covers are small and would
 *   look soft when stretched).
 *
 * The blurred copies are made once per source from a downscaled bitmap and cached; drawing a frame only
 * moves and scales finished pictures. Scenes and covers that are too light for the white text get
 * just enough extra shade behind it ([SceneShade]).
 * [dynamic] adds a slow ~30s Ken Burns pan/zoom, skipped when system animations are off.
 */
@Composable
fun SceneBackground(
    source: SceneSource,
    mode: SceneMode,
    dark: Boolean,
    modifier: Modifier = Modifier,
    dynamic: Boolean = false,
    /** Whether the home 每日推荐 white hero text is shown (false on empty library). */
    heroShade: Boolean = true,
    /** Told with each picture whether it is light under the lyrics, see [SceneShade.lightUnderLyrics]. */
    onLightScene: (Boolean) -> Unit = {},
) {
    val context = LocalContext.current
    val density = LocalDensity.current
    val sceneId = (source as? SceneSource.Builtin)?.id
    val palette = remember(sceneId, dark) { SceneTintPalette.forScene(sceneId, dark) }
    val bgBase = if (mode == SceneMode.PLAYER) Color(0xFF101114) else Color((0xFF000000L or palette.canvasRgb).toInt())
    BoxWithConstraints(modifier.fillMaxSize().background(bgBase)) {
        val widthPx = max(1, constraints.maxWidth.takeIf { constraints.hasBoundedWidth } ?: 1080)
        val heightPx = max(1, constraints.maxHeight.takeIf { constraints.hasBoundedHeight } ?: 2400)

        // Keeps the previous scene until the next one is decoded, so changing scene / track is a true
        // cross-fade instead of fading through the empty background.
        var layers by remember { mutableStateOf<SceneLayers?>(null) }
        LaunchedEffect(source.key, widthPx, heightPx, density.density) {
            layers = withContext(Dispatchers.Default) {
                val sharp = loadSceneBitmap(context, source, widthPx, heightPx) ?: return@withContext null
                ensureActive()
                SceneBlurCache.layers(source, sharp, widthPx, heightPx, density.density)
            }
        }
        // None yet, or one that would not load: not a light one, whatever the picture before it was.
        LaunchedEffect(layers) { onLightScene(layers?.let { SceneShade.lightUnderLyrics(it.lightness) } == true) }
        // API 28–30: hand the pre-blurred home scene to the glass above (no live backdrop blur there).
        val sink = LocalSceneFallbackSink.current
        val fallback = if (mode == SceneMode.HOME) layers?.far else null
        DisposableEffect(sink, fallback) {
            sink?.fallbackScene = fallback
            onDispose { if (sink != null && sink.fallbackScene === fallback) sink.fallbackScene = null }
        }
        val motion = Modifier.kenBurns(layers != null && dynamic && !stillDecor() && !LocalCoveredByPlayer.current)
        val dim = dark && mode == SceneMode.HOME
        val sharpFilter = remember(dim) { if (dim) ColorFilter.colorMatrix(dimMatrix()) else null }
        val lightHome = !dark && mode == SceneMode.HOME
        val blurFilter = remember(dim, lightHome) {
            ColorFilter.colorMatrix(
                ColorMatrix().apply {
                    setToSaturation(if (lightHome) BlurMath.SATURATION_LIGHT else BlurMath.SATURATION)
                    if (dim) timesAssign(dimMatrix())
                    else if (lightHome) timesAssign(ColorMatrix().apply { setToScale(BlurMath.LIGHT_BLUR_LIFT, BlurMath.LIGHT_BLUR_LIFT, BlurMath.LIGHT_BLUR_LIFT, 1f) })
                },
            )
        }

        val fade = MotionPolicy.duration(Motion.PLAYER, LocalReduceMotion.current)
        Crossfade(targetState = layers, animationSpec = Motion.tween(fade), label = "scene") { current ->
            if (current != null) Box(Modifier.fillMaxSize()) {
                val fullBlur = mode == SceneMode.PLAYER && current.isCover
                // An extremely wide or tall picture is not blown up to cover everything; its blur fills the rest.
                if (fullBlur || current.capped) BlurLayer(current.far, blurFilter, null, motion)
                if (!fullBlur) {
                    Image(
                        bitmap = current.sharp,
                        contentDescription = null,
                        contentScale = SceneCrop,
                        colorFilter = sharpFilter,
                        modifier = Modifier.fillMaxSize().then(motion),
                    )
                }
                if (mode == SceneMode.HOME) {
                    BlurLayer(current.near, blurFilter, SceneGradients.homeBlurMaskNear, motion)
                    BlurLayer(current.far, blurFilter, SceneGradients.homeBlurMaskFar, motion)
                }
            }
            // Fade each picture with its own shade. Reading the new target here would
            // briefly reveal the unshaded outgoing image on a dark or failed load.
            when (mode) {
                SceneMode.HOME -> {
                    val homeShade = remember(palette.scrimRgb) { SceneGradients.homeShadeBand(palette.scrimRgb, 0.22f).toBrush() }
                    val homeWash = remember(dark, palette) { SceneGradients.homeTint(dark, palette.canvasRgb, palette.scrimRgb).toBrush() }
                    val glowColor = remember(palette.glowRgb) { Color((0xFF000000L or palette.glowRgb).toInt()) }
                    val glowBrush = remember(glowColor, dark, widthPx, heightPx) {
                        val peak = if (dark) 0.24f else 0.26f
                        Brush.radialGradient(
                            0f to glowColor.copy(alpha = peak),
                            0.55f to glowColor.copy(alpha = peak * 0.35f),
                            1f to Color.Transparent,
                            center = Offset(widthPx * 0.5f, heightPx * 0.46f),
                            radius = max(widthPx, heightPx) * 0.42f,
                        )
                    }
                    if (heroShade) Box(Modifier.fillMaxSize().background(homeShade))
                    val extraShade = remember(current, dark, palette.scrimRgb, heroShade) {
                        current?.lightness?.let { SceneShade.extra(it, mode, dark, palette.scrimRgb, includeHeroBand = heroShade) }.orEmpty()
                    }
                    // Draw extra hero shade BEFORE the light cloud-mist wash so it never smudges the misty dissolve.
                    if (extraShade.isNotEmpty()) Box(Modifier.fillMaxSize().background(remember(extraShade) { extraShade.toBrush() }))
                    Box(Modifier.fillMaxSize().background(homeWash))
                    Box(Modifier.fillMaxSize().background(glowBrush))
                }
                SceneMode.PLAYER -> {
                    Box(Modifier.fillMaxSize().background(remember { SceneGradients.playerShade.toBrush() }))
                    val extraShade = remember(current, dark) { current?.lightness?.let { SceneShade.extra(it, mode, dark) }.orEmpty() }
                    if (extraShade.isNotEmpty()) Box(Modifier.fillMaxSize().background(remember(extraShade) { extraShade.toBrush() }))
                }
            }
        }
    }
}

/** A blurred copy of the scene shown through a vertical [mask] (DstIn). */
@Composable
private fun BlurLayer(bitmap: ImageBitmap, filter: ColorFilter, mask: List<SceneStop>?, modifier: Modifier = Modifier) {
    val brush = remember(mask) { mask?.toBrush() }
    Box(Modifier.fillMaxSize().then(if (brush != null) Modifier.sceneMask(brush) else Modifier)) {
        Image(
            bitmap = bitmap,
            contentDescription = null,
            contentScale = ContentScale.Crop,
            colorFilter = filter,
            filterQuality = FilterQuality.Low,
            modifier = Modifier.fillMaxSize().then(modifier),
        )
    }
}

/** Software canvases can replay an offscreen RenderNode directly onto its parent. Isolate DstIn there too. */
internal fun Modifier.sceneMask(brush: Brush): Modifier =
    graphicsLayer { compositingStrategy = CompositingStrategy.Offscreen }
        .drawWithContent {
            val canvas = drawContext.canvas.nativeCanvas
            val layer = if (canvas.isHardwareAccelerated) null else canvas.saveLayer(0f, 0f, size.width, size.height, null)
            try {
                drawContent()
                drawRect(brush, blendMode = BlendMode.DstIn)
            } finally {
                if (layer != null) canvas.restoreToCount(layer)
            }
        }

private fun dimMatrix() = ColorMatrix().apply { setToScale(BlurMath.DARK_DIM, BlurMath.DARK_DIM, BlurMath.DARK_DIM, 1f) }

@Immutable
private class SceneLayers(
    val key: String,
    val isCover: Boolean,
    val sharp: ImageBitmap,
    val near: ImageBitmap,
    val far: ImageBitmap,
    /** The picture does not cover the view even at [MAX_SCENE_SCALE]. */
    val capped: Boolean,
    val lightness: SceneLightness,
) {
    override fun equals(other: Any?) = other is SceneLayers && other.key == key && other.sharp === sharp && other.far === far
    override fun hashCode() = key.hashCode()
}

private const val MAX_SCENE_SCALE = 3f

/** ContentScale.Crop up to [MAX_SCENE_SCALE]. */
private val SceneCrop = object : ContentScale {
    override fun computeScaleFactor(srcSize: Size, dstSize: Size): ScaleFactor {
        val scale = ContentScale.Crop.computeScaleFactor(srcSize, dstSize).scaleX.coerceAtMost(MAX_SCENE_SCALE)
        return ScaleFactor(scale, scale)
    }
}

fun List<SceneStop>.toBrush(): Brush = Brush.verticalGradient(
    colorStops = map { it.position to Color(it.argb.toInt()) }.toTypedArray(),
)

@Composable
private fun Modifier.kenBurns(enabled: Boolean): Modifier {
    if (!enabled) return this
    val transition = rememberInfiniteTransition(label = "kenBurns")
    // One way takes 15s, so a full there-and-back cycle is ~30s.
    val t by transition.animateFloat(
        initialValue = 0f,
        targetValue = 1f,
        animationSpec = infiniteRepeatable(tween(15_000, easing = LinearEasing), RepeatMode.Reverse),
        label = "kenBurnsT",
    )
    return graphicsLayer {
        val s = 1.06f + 0.06f * t
        scaleX = s
        scaleY = s
        translationX = (t - 0.5f) * 0.05f * size.width
        translationY = (0.5f - t) * 0.03f * size.height
    }
}

/** Live blur behind glass: API 31+, not on low-RAM devices. */
internal fun supportsRenderEffectBlur(context: Context): Boolean {
    if (Build.VERSION.SDK_INT < Build.VERSION_CODES.S) return false
    val am = context.getSystemService(Context.ACTIVITY_SERVICE) as? ActivityManager
    return am?.isLowRamDevice != true
}

fun systemAnimationsEnabled(context: Context): Boolean =
    Settings.Global.getFloat(context.contentResolver, Settings.Global.ANIMATOR_DURATION_SCALE, 1f) > 0f

/**
 * Loads the scene as a software bitmap sized for a [widthPx]×[heightPx] crop. Built-ins are bundled
 * WebP photos (see [BuiltinSceneAssets]); covers / user images go through Coil.
 */
suspend fun loadSceneBitmap(context: Context, source: SceneSource, widthPx: Int, heightPx: Int): ImageBitmap? = when (source) {
    is SceneSource.Builtin -> withContext(Dispatchers.IO) { BuiltinSceneAssets.scene(context, source.id, widthPx, heightPx) }
    is SceneSource.Cover -> loadWithCoil(context, source.uri, widthPx, heightPx)
    is SceneSource.User -> loadWithCoil(context, source.file, widthPx, heightPx)
}

/** Decodes and caches the bundled built-in scene photos and their picker thumbnails. */
object BuiltinSceneAssets {
    // Asset dimensions do not change within a process. Avoid reopening a
    // bundled WebP for bounds on every warm visit to the same scene.
    private val dimensions = LruCache<String, Pair<Int, Int>>(32)
    private val cache = object : LruCache<String, ImageBitmap>(24 * 1024 * 1024) {
        override fun sizeOf(key: String, value: ImageBitmap) = value.width * value.height * 4
    }

    fun clear() {
        cache.evictAll()
        dimensions.evictAll()
    }

    /** Full scene, subsampled by a power of two while still covering [widthPx]×[heightPx]. Null if the asset is missing. */
    fun scene(context: Context, id: String, widthPx: Int, heightPx: Int): ImageBitmap? {
        val path = BuiltinScenes.assetPath(BuiltinScenes.byId(id)?.id ?: BuiltinScenes.DEFAULT_ID)
        val (width, height) = dimensions.get(path) ?: run {
            val bounds = BitmapFactory.Options().apply { inJustDecodeBounds = true }
            runCatching { context.assets.open(path).use { BitmapFactory.decodeStream(it, null, bounds) } }
            if (bounds.outWidth <= 0 || bounds.outHeight <= 0) return null
            (bounds.outWidth to bounds.outHeight).also { dimensions.put(path, it) }
        }
        var sample = 1
        while (width / (sample * 2) >= widthPx.coerceAtLeast(1) && height / (sample * 2) >= heightPx.coerceAtLeast(1)) sample *= 2
        return decode(context, path, sample)
    }

    /** 360×480 thumbnail for the 换场景 grid. */
    fun thumb(context: Context, id: String): ImageBitmap? = decode(context, BuiltinScenes.thumbAssetPath(id), 1)

    private fun decode(context: Context, path: String, sample: Int): ImageBitmap? {
        val key = "$path@$sample"
        cache.get(key)?.let { return it }
        val options = BitmapFactory.Options().apply {
            inSampleSize = sample
            inPreferredConfig = Bitmap.Config.ARGB_8888
        }
        val bitmap = runCatching { context.assets.open(path).use { BitmapFactory.decodeStream(it, null, options) } }.getOrNull()
            ?: return null
        return bitmap.asImageBitmap().also { cache.put(key, it) }
    }
}

private suspend fun loadWithCoil(context: Context, data: Any, widthPx: Int, heightPx: Int): ImageBitmap? {
    val request = ImageRequest.Builder(context)
        .data(data)
        .size(widthPx, heightPx)
        .scale(Scale.FILL)
        .precision(Precision.INEXACT)
        .allowHardware(false)
        .build()
    val result = context.imageLoader.execute(request) as? SuccessResult ?: return null
    val bitmap = (result.drawable as? BitmapDrawable)?.bitmap ?: return null
    return visiblePart(bitmap, widthPx, heightPx).asImageBitmap()
}

/** What a centred crop to the view shows. A panorama would otherwise keep several screens in memory. */
private fun visiblePart(bitmap: Bitmap, viewW: Int, viewH: Int): Bitmap {
    val scale = max(viewW.toFloat() / bitmap.width, viewH.toFloat() / bitmap.height)
    val w = (viewW / scale).roundToInt().coerceIn(1, bitmap.width)
    val h = (viewH / scale).roundToInt().coerceIn(1, bitmap.height)
    if (w == bitmap.width && h == bitmap.height) return bitmap
    return Bitmap.createBitmap(bitmap, (bitmap.width - w) / 2, (bitmap.height - h) / 2, w, h)
}

/** Frees the pictures kept for scenes: the blurred ones when the app is left, all of them when memory runs short. */
internal fun trimSceneCaches(all: Boolean) {
    SceneBlurCache.clear()
    if (all) BuiltinSceneAssets.clear()
}

/** Downscale by 8, stack-blur in Kotlin with two strengths, cache by source + target size. */
private object SceneBlurCache {
    private class Blurred(val near: ImageBitmap, val far: ImageBitmap, val lightness: SceneLightness)

    private val cache = object : LruCache<String, Blurred>(8 * 1024 * 1024) {
        override fun sizeOf(key: String, value: Blurred) = value.far.width * value.far.height * 8
    }

    fun clear() = cache.evictAll()

    suspend fun layers(source: SceneSource, sharp: ImageBitmap, viewW: Int, viewH: Int, density: Float): SceneLayers {
        val cropScale = max(viewW.toFloat() / sharp.width, viewH.toFloat() / sharp.height)
        val blurred = blurred(source, sharp, cropScale, viewW, viewH, density)
        return SceneLayers(
            source.key, source is SceneSource.Cover, sharp, blurred.near, blurred.far, cropScale > MAX_SCENE_SCALE,
            blurred.lightness,
        )
    }

    private suspend fun blurred(source: SceneSource, sharp: ImageBitmap, cropScale: Float, viewW: Int, viewH: Int, density: Float): Blurred {
        val cacheKey = "${source.key}@${viewW}x$viewH/$density"
        cache.get(cacheKey)?.let { return it }
        // Scale the whole source so that, cropped like the sharp layer, it is 1/8 of the view.
        val (w, h) = BlurMath.downscaledSize(
            (sharp.width * cropScale).roundToInt().coerceAtLeast(1),
            (sharp.height * cropScale).roundToInt().coerceAtLeast(1),
        )
        val small = Bitmap.createScaledBitmap(sharp.asAndroidBitmap(), w, h, true)
            .let { if (it.config == Bitmap.Config.ARGB_8888) it else it.copy(Bitmap.Config.ARGB_8888, false) }
        val pixels = IntArray(w * h)
        small.getPixels(pixels, 0, w, 0, 0, w, h)
        suspend fun blur(dp: Float): ImageBitmap {
            currentCoroutineContext().ensureActive()
            val out = StackBlur.blur(pixels, w, h, BlurMath.fallbackRadius(dp * BlurMath.STACK_BLUR_GAIN, density))
            return Bitmap.createBitmap(out, w, h, Bitmap.Config.ARGB_8888).asImageBitmap()
        }
        // Covers are only seen fully blurred, and are small: a little softer than photos.
        val far = blur(if (source is SceneSource.Cover) BlurMath.HOME_BLUR_DP * 1.6f else BlurMath.HOME_BLUR_DP)
        return Blurred(blur(BlurMath.HOME_BLUR_NEAR_DP), far, SceneLightness.of(pixels, w, h, viewW.toFloat() / viewH))
            .also {
                currentCoroutineContext().ensureActive()
                cache.put(cacheKey, it)
            }
    }
}
