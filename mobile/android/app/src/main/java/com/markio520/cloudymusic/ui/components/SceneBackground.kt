package com.markio520.cloudymusic.ui.components

import android.app.ActivityManager
import android.content.Context
import android.graphics.Bitmap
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
import androidx.compose.runtime.produceState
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
import com.markio520.cloudymusic.data.scene.SceneSource
import kotlin.math.max
import kotlin.math.roundToInt
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext

enum class SceneMode { HOME, PLAYER }

/**
 * Full-screen scene image shared by 首页 and the 沉浸场景 player.
 *
 * - HOME: sharp image, a blurred (26dp, saturation 1.3) copy revealed progressively from 30% to 44%
 *   of the height, a shade band behind the 每日推荐 line and the light/dark wash (gap-report §5.2).
 * - PLAYER: image + black gradient; a followed cover is fully blurred (covers are small and would
 *   look soft when stretched).
 *
 * Blur uses RenderEffect on API 31+ (non low-RAM). On API 28–30 (where `Modifier.blur` does nothing)
 * a downscaled copy is stack-blurred once per source and cached.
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
        val fullBlur = mode == SceneMode.PLAYER && source is SceneSource.Cover
        val needsBlur = mode == SceneMode.HOME || fullBlur

        val layers by produceState<SceneLayers?>(null, source.key, widthPx, heightPx, needsBlur, useRenderEffect) {
            value = withContext(Dispatchers.Default) {
                val sharp = loadSceneBitmap(context, source, widthPx, heightPx) ?: return@withContext null
                val blurred = if (needsBlur && !useRenderEffect) {
                    SceneBlurCache.blurredCopy(source.key, sharp, widthPx, heightPx, density.density)
                } else null
                SceneLayers(source.key, sharp, blurred)
            }
        }
        val motion = rememberKenBurns(dynamic && systemAnimationsEnabled(context))
        val saturate = remember { ColorFilter.colorMatrix(ColorMatrix().apply { setToSaturation(BlurMath.SATURATION) }) }

        Crossfade(targetState = layers, label = "scene") { current ->
            if (current == null) return@Crossfade
            Box(Modifier.fillMaxSize()) {
                if (!fullBlur) {
                    Image(
                        bitmap = current.sharp,
                        contentDescription = null,
                        contentScale = ContentScale.Crop,
                        modifier = Modifier.fillMaxSize().then(motion),
                    )
                }
                if (needsBlur) {
                    val mask = if (fullBlur) null else SceneGradients.homeBlurMask.toBrush()
                    Box(
                        Modifier
                            .fillMaxSize()
                            .graphicsLayer { compositingStrategy = CompositingStrategy.Offscreen }
                            .drawWithContent {
                                drawContent()
                                if (mask != null) drawRect(mask, blendMode = BlendMode.DstIn)
                            },
                    ) {
                        val blurModifier = if (current.blurred == null) {
                            Modifier.graphicsLayer {
                                renderEffect = blurRenderEffect(if (fullBlur) blurPx * 1.6f else blurPx)
                            }
                        } else Modifier
                        Image(
                            bitmap = current.blurred ?: current.sharp,
                            contentDescription = null,
                            contentScale = ContentScale.Crop,
                            colorFilter = saturate,
                            filterQuality = FilterQuality.Low,
                            modifier = Modifier.fillMaxSize().then(motion).then(blurModifier),
                        )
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

private fun supportsRenderEffectBlur(context: Context): Boolean {
    if (Build.VERSION.SDK_INT < Build.VERSION_CODES.S) return false
    val am = context.getSystemService(Context.ACTIVITY_SERVICE) as? ActivityManager
    return am?.isLowRamDevice != true
}

fun systemAnimationsEnabled(context: Context): Boolean =
    Settings.Global.getFloat(context.contentResolver, Settings.Global.ANIMATOR_DURATION_SCALE, 1f) > 0f

/**
 * Loads the scene as a software bitmap sized for a [widthPx]×[heightPx] crop. Built-ins render at
 * up to 720px wide (they are smooth illustrations); covers / user images go through Coil.
 */
suspend fun loadSceneBitmap(context: Context, source: SceneSource, widthPx: Int, heightPx: Int): ImageBitmap? = when (source) {
    is SceneSource.Builtin -> {
        val w = widthPx.coerceAtMost(720)
        val h = (heightPx.toFloat() * w / widthPx).roundToInt().coerceAtLeast(1)
        withContext(Dispatchers.Default) { BuiltinSceneArt.render(source.id, w, h) }
    }
    is SceneSource.Cover -> loadWithCoil(context, source.uri, widthPx, heightPx)
    is SceneSource.User -> loadWithCoil(context, source.file, widthPx, heightPx)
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
