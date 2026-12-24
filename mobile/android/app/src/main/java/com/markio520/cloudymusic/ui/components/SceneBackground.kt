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
import androidx.compose.ui.graphics.asComposeRenderEffect
import androidx.compose.ui.graphics.asImageBitmap
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.unit.dp
import coil.imageLoader
import coil.request.ImageRequest
import coil.request.SuccessResult
import coil.size.Precision
import com.markio520.cloudymusic.data.scene.BuiltinScenes
import com.markio520.cloudymusic.data.scene.SceneSource
import kotlin.math.max
import kotlin.math.roundToInt
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext

enum class SceneMode { HOME, PLAYER }

/**
 * Full-screen scene image shared by 首页 and the 沉浸场景 player.
 *
 * - HOME (design HB1/HB2): the top ~40% stays sharp; below it two blurred copies (9dp, then 26dp
 *   with saturation 1.3, muted in light mode) fade in through long smoothstep masks, so there is no seam where the blur
 *   starts. A faint shade sits behind the 每日推荐 line and a frosted light/dark wash covers the
 *   lower part. Dark mode dims every layer evenly ([BlurMath.DARK_DIM]) so the photo keeps its hue.
 * - PLAYER: image + black gradient; a followed cover is fully blurred (covers are small and would
 *   look soft when stretched).
 *
 * Blur uses RenderEffect on API 31+ (non low-RAM). On API 28–30 (where `Modifier.blur` does nothing)
 * a downscaled copy is stack-blurred once per source and cached, and shown through one longer mask.
 * [dynamic] adds a slow ~30s Ken Burns pan/zoom, skipped when system animations are off.
 */
@Composable
fun SceneBackground(
    source: SceneSource,
    mode: SceneMode,
    dark: Boolean,
    modifier: Modifier = Modifier,
    dynamic: Boolean = false,
) {
    val context = LocalContext.current
    val density = LocalDensity.current
    BoxWithConstraints(modifier.fillMaxSize().background(if (mode == SceneMode.PLAYER || dark) Color(0xFF101114) else Color(0xFFE9EEF3))) {
        val widthPx = max(1, constraints.maxWidth.takeIf { constraints.hasBoundedWidth } ?: 1080)
        val heightPx = max(1, constraints.maxHeight.takeIf { constraints.hasBoundedHeight } ?: 2400)
        val useRenderEffect = remember { supportsRenderEffectBlur(context) }
        val blurPx = with(density) { BlurMath.HOME_BLUR_DP.dp.toPx() }
        val nearBlurPx = with(density) { BlurMath.HOME_BLUR_NEAR_DP.dp.toPx() }
        val fullBlur = mode == SceneMode.PLAYER && source is SceneSource.Cover
        val needsBlur = mode == SceneMode.HOME || fullBlur

        // Keeps the previous scene until the next one is decoded, so changing scene / track is a true
        // cross-fade instead of fading through the empty background.
        var layers by remember { mutableStateOf<SceneLayers?>(null) }
        LaunchedEffect(source.key, widthPx, heightPx, needsBlur, useRenderEffect) {
            layers = withContext(Dispatchers.Default) {
                val sharp = loadSceneBitmap(context, source, widthPx, heightPx) ?: return@withContext null
                val blurred = if (needsBlur && !useRenderEffect) {
                    SceneBlurCache.blurredCopy(source.key, sharp, widthPx, heightPx, density.density)
                } else null
                SceneLayers(source.key, sharp, blurred)
            }
        }
        // API 28–30: hand the pre-blurred home scene to the glass above (no live backdrop blur there).
        val sink = LocalSceneFallbackSink.current
        val fallback = if (mode == SceneMode.HOME) layers?.blurred else null
        DisposableEffect(sink, fallback) {
            sink?.fallbackScene = fallback
            onDispose { if (sink != null && sink.fallbackScene === fallback) sink.fallbackScene = null }
        }
        val motion = rememberKenBurns(dynamic && !LocalReduceMotion.current && !LocalCoveredByPlayer.current)
        val dim = dark && mode == SceneMode.HOME
        val sharpFilter = remember(dim) { if (dim) ColorFilter.colorMatrix(dimMatrix()) else null }
        val lightHome = !dark && mode == SceneMode.HOME
        val blurFilter = remember(dim, lightHome) {
            ColorFilter.colorMatrix(
                ColorMatrix().apply {
                    setToSaturation(if (lightHome) BlurMath.SATURATION_LIGHT else BlurMath.SATURATION)
                    if (dim) timesAssign(dimMatrix())
                },
            )
        }

        Crossfade(targetState = layers, animationSpec = Motion.tween(Motion.PLAYER), label = "scene") { current ->
            if (current == null) return@Crossfade
            Box(Modifier.fillMaxSize()) {
                if (!fullBlur) {
                    Image(
                        bitmap = current.sharp,
                        contentDescription = null,
                        contentScale = ContentScale.Crop,
                        colorFilter = sharpFilter,
                        modifier = Modifier.fillMaxSize().then(motion),
                    )
                }
                when {
                    fullBlur -> BlurLayer(current.blurred ?: current.sharp, blurFilter, motion, mask = null,
                        radiusPx = if (current.blurred == null) blurPx * 1.6f else 0f)
                    mode == SceneMode.HOME && current.blurred != null ->
                        BlurLayer(current.blurred, blurFilter, motion, SceneGradients.homeBlurMask, radiusPx = 0f)
                    mode == SceneMode.HOME -> {
                        BlurLayer(current.sharp, blurFilter, motion, SceneGradients.homeBlurMaskNear, radiusPx = nearBlurPx)
                        BlurLayer(current.sharp, blurFilter, motion, SceneGradients.homeBlurMaskFar, radiusPx = blurPx)
                    }
                }
            }
        }

        when (mode) {
            SceneMode.HOME -> {
                Box(Modifier.fillMaxSize().background(SceneGradients.homeShadeBand.toBrush()))
                Box(Modifier.fillMaxSize().background(SceneGradients.homeTint(dark).toBrush()))
            }
            SceneMode.PLAYER -> Box(Modifier.fillMaxSize().background(SceneGradients.playerShade.toBrush()))
        }
    }
}

/** A blurred copy of the scene shown through a vertical [mask] (DstIn); [radiusPx] 0 = already blurred. */
@Composable
private fun BlurLayer(bitmap: ImageBitmap, filter: ColorFilter, motion: Modifier, mask: List<SceneStop>?, radiusPx: Float) {
    val brush = remember(mask) { mask?.toBrush() }
    Box(
        Modifier
            .fillMaxSize()
            .graphicsLayer { compositingStrategy = CompositingStrategy.Offscreen }
            .drawWithContent {
                drawContent()
                if (brush != null) drawRect(brush, blendMode = BlendMode.DstIn)
            },
    ) {
        val blurModifier = if (radiusPx > 0f) Modifier.graphicsLayer { renderEffect = blurRenderEffect(radiusPx) } else Modifier
        Image(
            bitmap = bitmap,
            contentDescription = null,
            contentScale = ContentScale.Crop,
            colorFilter = filter,
            filterQuality = FilterQuality.Low,
            modifier = Modifier.fillMaxSize().then(motion).then(blurModifier),
        )
    }
}

private fun dimMatrix() = ColorMatrix().apply { setToScale(BlurMath.DARK_DIM, BlurMath.DARK_DIM, BlurMath.DARK_DIM, 1f) }

@Immutable
private class SceneLayers(val key: String, val sharp: ImageBitmap, val blurred: ImageBitmap?) {
    override fun equals(other: Any?) = other is SceneLayers && other.key == key && other.sharp === sharp && other.blurred === blurred
    override fun hashCode() = key.hashCode()
}

fun List<SceneStop>.toBrush(): Brush = Brush.verticalGradient(
    colorStops = map { it.position to Color(it.argb.toInt()) }.toTypedArray(),
)

@Composable
private fun rememberKenBurns(enabled: Boolean): Modifier {
    if (!enabled) return Modifier
    val transition = rememberInfiniteTransition(label = "kenBurns")
    // One way takes 15s, so a full there-and-back cycle is ~30s.
    val t by transition.animateFloat(
        initialValue = 0f,
        targetValue = 1f,
        animationSpec = infiniteRepeatable(tween(15_000, easing = LinearEasing), RepeatMode.Reverse),
        label = "kenBurnsT",
    )
    return Modifier.graphicsLayer {
        val s = 1.06f + 0.06f * t
        scaleX = s
        scaleY = s
        translationX = (t - 0.5f) * 0.05f * size.width
        translationY = (0.5f - t) * 0.03f * size.height
    }
}

private fun blurRenderEffect(radiusPx: Float): androidx.compose.ui.graphics.RenderEffect? =
    if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.S) {
        android.graphics.RenderEffect.createBlurEffect(radiusPx, radiusPx, android.graphics.Shader.TileMode.CLAMP)
            .asComposeRenderEffect()
    } else null

/** Live blur (scenes and glass alike): API 31+, not on low-RAM devices. */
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
    private val cache = object : LruCache<String, ImageBitmap>(24 * 1024 * 1024) {
        override fun sizeOf(key: String, value: ImageBitmap) = value.width * value.height * 4
    }

    /** Full scene, subsampled by a power of two while still covering [widthPx]×[heightPx]. Null if the asset is missing. */
    fun scene(context: Context, id: String, widthPx: Int, heightPx: Int): ImageBitmap? {
        val path = BuiltinScenes.assetPath(BuiltinScenes.byId(id)?.id ?: BuiltinScenes.DEFAULT_ID)
        val bounds = BitmapFactory.Options().apply { inJustDecodeBounds = true }
        runCatching { context.assets.open(path).use { BitmapFactory.decodeStream(it, null, bounds) } }.getOrNull()
        var sample = 1
        if (bounds.outWidth > 0 && bounds.outHeight > 0) {
            while (bounds.outWidth / (sample * 2) >= widthPx && bounds.outHeight / (sample * 2) >= heightPx) sample *= 2
        }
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
        .precision(Precision.INEXACT)
        .allowHardware(false)
        .build()
    val result = context.imageLoader.execute(request) as? SuccessResult ?: return null
    val bitmap = (result.drawable as? BitmapDrawable)?.bitmap ?: return null
    return bitmap.asImageBitmap()
}

/** API 28–30 fallback: downscale by 8, stack-blur in Kotlin, cache by source + target size. */
private object SceneBlurCache {
    private val cache = object : LruCache<String, ImageBitmap>(8 * 1024 * 1024) {
        override fun sizeOf(key: String, value: ImageBitmap) = value.width * value.height * 4
    }

    fun blurredCopy(key: String, sharp: ImageBitmap, viewW: Int, viewH: Int, density: Float): ImageBitmap {
        val cacheKey = "$key@${viewW}x$viewH"
        cache.get(cacheKey)?.let { return it }
        // Scale the whole source so that, cropped like the sharp layer, it is 1/8 of the view.
        val cropScale = max(viewW.toFloat() / sharp.width, viewH.toFloat() / sharp.height)
        val (w, h) = BlurMath.downscaledSize(
            (sharp.width * cropScale).roundToInt().coerceAtLeast(1),
            (sharp.height * cropScale).roundToInt().coerceAtLeast(1),
        )
        val small = Bitmap.createScaledBitmap(sharp.asAndroidBitmap(), w, h, true)
            .let { if (it.config == Bitmap.Config.ARGB_8888) it else it.copy(Bitmap.Config.ARGB_8888, false) }
        val pixels = IntArray(w * h)
        small.getPixels(pixels, 0, w, 0, 0, w, h)
        val blurred = StackBlur.blur(pixels, w, h, BlurMath.fallbackRadius(BlurMath.HOME_BLUR_DP, density))
        val out = Bitmap.createBitmap(blurred, w, h, Bitmap.Config.ARGB_8888).asImageBitmap()
        cache.put(cacheKey, out)
        return out
    }
}
