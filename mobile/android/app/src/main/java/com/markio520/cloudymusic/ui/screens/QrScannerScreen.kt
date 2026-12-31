package com.markio520.cloudymusic.ui.screens

import com.markio520.cloudymusic.ui.components.CloudyIcons
import android.content.Context
import android.graphics.ImageDecoder
import android.net.Uri
import android.os.SystemClock
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.PickVisualMediaRequest
import androidx.activity.result.contract.ActivityResultContracts
import androidx.camera.core.Camera
import androidx.camera.core.FocusMeteringAction
import androidx.compose.foundation.gestures.detectTapGestures
import androidx.compose.foundation.gestures.detectTransformGestures
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.semantics.LiveRegionMode
import androidx.compose.ui.semantics.liveRegion
import androidx.compose.ui.semantics.semantics
import androidx.lifecycle.Observer
import com.google.zxing.BarcodeFormat
import com.google.zxing.DecodeHintType
import com.google.zxing.RGBLuminanceSource
import com.google.zxing.common.GlobalHistogramBinarizer
import com.markio520.cloudymusic.ui.isPairingInvite
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import android.util.Size
import androidx.camera.core.CameraSelector
import androidx.camera.core.CameraState
import androidx.camera.core.ImageAnalysis
import androidx.camera.core.Preview
import androidx.camera.core.resolutionselector.ResolutionSelector
import androidx.camera.core.resolutionselector.ResolutionStrategy
import androidx.camera.lifecycle.ProcessCameraProvider
import androidx.camera.view.PreviewView
import androidx.compose.foundation.background
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.layout.heightIn
import androidx.compose.material3.ButtonDefaults
import androidx.compose.ui.graphics.Path
import androidx.compose.ui.graphics.StrokeCap
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.semantics.clearAndSetSemantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.unit.dp
import androidx.compose.ui.viewinterop.AndroidView
import androidx.core.content.ContextCompat
import androidx.lifecycle.compose.LocalLifecycleOwner
import com.google.zxing.BinaryBitmap
import com.markio520.cloudymusic.ui.theme.CloudyType
import com.google.zxing.common.HybridBinarizer
import com.google.zxing.MultiFormatReader
import com.google.zxing.PlanarYUVLuminanceSource
import java.nio.ByteBuffer
import java.util.concurrent.Executors

/**
 * Offline CameraX + ZXing QR Code scanner for Private Cloud pairing links.
 * Requires zero Google Play Services dependencies. Only a pairing link ends the scan; a picture of the code
 * (e.g. sent in a chat) can be picked instead, with the system picker and no storage permission.
 */
@Composable
fun QrScannerScreen(
    onScanned: (String) -> Unit,
    onClose: () -> Unit,
) {
    val context = LocalContext.current
    val lifecycleOwner = LocalLifecycleOwner.current
    val previewView = remember(context) { PreviewView(context) }
    val scanned by rememberUpdatedState(onScanned)
    val gate = remember { PairingScanGate() }
    var cameraError by remember { mutableStateOf<String?>(null) }
    var camera by remember { mutableStateOf<Camera?>(null) }
    var torch by remember { mutableStateOf(false) }
    // Counted, so the same wording shown again gets its full time.
    var hint by remember { mutableStateOf<Pair<Int, String>?>(null) }
    val showHint: (String) -> Unit = { hint = ((hint?.first ?: 0) + 1) to it }
    LaunchedEffect(hint) {
        if (hint != null) {
            delay(PairingScanGate.REPEAT_MS)
            hint = null
        }
    }
    val onText: (String) -> Unit = { text ->
        when (gate.offer(text, SystemClock.elapsedRealtime())) {
            PairingScanGate.Verdict.ACCEPT -> scanned(text)
            PairingScanGate.Verdict.REJECT -> showHint("这不是配对码")
            PairingScanGate.Verdict.IGNORE -> Unit
        }
    }

    DisposableEffect(previewView, lifecycleOwner) {
        val executor = Executors.newSingleThreadExecutor()
        val main = ContextCompat.getMainExecutor(context)
        val providerFuture = ProcessCameraProvider.getInstance(context)
        var cameraProvider: ProcessCameraProvider? = null
        var analyzer: ImageAnalysis? = null
        var disposed = false
        // A camera that is taken or blocked by policy fails after binding.
        val stateObserver = Observer<CameraState> { state -> cameraError = state.error?.let { cameraErrorText(it.code) } }
        providerFuture.addListener({
            if (disposed) return@addListener
            val provider = runCatching { providerFuture.get() }.getOrNull() ?: run {
                cameraError = "无法打开相机"
                return@addListener
            }
            cameraProvider = provider
            val preview = Preview.Builder().build().also {
                it.surfaceProvider = previewView.surfaceProvider
            }
            val reader = MultiFormatReader()
            val resolutionSelector = ResolutionSelector.Builder()
                .setResolutionStrategy(
                    ResolutionStrategy(Size(1280, 720), ResolutionStrategy.FALLBACK_RULE_CLOSEST_HIGHER_THEN_LOWER),
                )
                .build()
            val analysis = ImageAnalysis.Builder()
                .setResolutionSelector(resolutionSelector)
                .setBackpressureStrategy(ImageAnalysis.STRATEGY_KEEP_ONLY_LATEST)
                .build()
            analyzer = analysis
            analysis.setAnalyzer(executor) { image ->
                try {
                    val plane = image.planes[0]
                    val text = decodePairingFrame(reader, plane.buffer, plane.rowStride, image.width, image.height)
                    if (!text.isNullOrBlank()) main.execute { if (!disposed) onText(text) }
                } finally {
                    image.close()
                }
            }
            runCatching {
                provider.unbindAll()
                provider.bindToLifecycle(lifecycleOwner, CameraSelector.DEFAULT_BACK_CAMERA, preview, analysis).also {
                    it.cameraInfo.cameraState.observe(lifecycleOwner, stateObserver)
                    camera = it
                }
            }.onFailure { cameraError = "没有可用的后置相机" }
        }, main)
        onDispose {
            disposed = true
            analyzer?.clearAnalyzer()
            // The state belongs to the camera and the owner is the activity: both outlive this page.
            camera?.cameraInfo?.cameraState?.removeObserver(stateObserver)
            cameraProvider?.unbindAll()
            executor.shutdown()
        }
    }

    val scope = rememberCoroutineScope()
    val picturePicker = rememberLauncherForActivityResult(ActivityResultContracts.PickVisualMedia()) { uri ->
        if (uri != null) scope.launch {
            val text = withContext(Dispatchers.Default) { decodeQrPicture(context, uri) }
            if (text != null && isPairingInvite(text)) scanned(text) else showHint("图片里没有配对码")
        }
    }

    Box(
        modifier = Modifier
            .fillMaxSize()
            .background(Color.Black),
    ) {
        AndroidView(factory = { previewView }, modifier = Modifier.fillMaxSize())
        Box(
            Modifier
                .fillMaxSize()
                .pointerInput(camera) {
                    val cam = camera ?: return@pointerInput
                    detectTransformGestures { _, _, zoom, _ ->
                        val state = cam.cameraInfo.zoomState.value ?: return@detectTransformGestures
                        cam.cameraControl.setZoomRatio((state.zoomRatio * zoom).coerceIn(state.minZoomRatio, state.maxZoomRatio))
                    }
                }
                .pointerInput(camera) {
                    val cam = camera ?: return@pointerInput
                    detectTapGestures { at ->
                        val point = previewView.meteringPointFactory.createPoint(at.x, at.y)
                        cam.cameraControl.startFocusAndMetering(FocusMeteringAction.Builder(point).build())
                    }
                },
        )

        // Minimalist Viewfinder Overlay
        Column(
            modifier = Modifier
                .fillMaxSize()
                .statusBarsPadding()
                .navigationBarsPadding()
                .padding(bottom = 20.dp),
            horizontalAlignment = Alignment.CenterHorizontally,
        ) {
            // Same place as the back button of every other page (PageTopBar).
            Row(
                modifier = Modifier.fillMaxWidth().heightIn(min = 52.dp).padding(horizontal = 8.dp),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                IconButton(onClick = onClose) {
                    Icon(CloudyIcons.Close, contentDescription = "关闭扫码", tint = Color.White, modifier = Modifier.size(28.dp))
                }
                Text("扫描配对码", fontSize = CloudyType.DialogTitle, fontWeight = FontWeight.Bold, color = Color.White)
            }
            Spacer(Modifier.weight(1f))
            val reason = cameraError
            if (reason != null) {
                Icon(CloudyIcons.Warning, contentDescription = null, tint = Color(0xFFFFC233), modifier = Modifier.size(36.dp))
                Spacer(Modifier.height(14.dp))
                Text(reason, Modifier.padding(horizontal = 20.dp), style = MaterialTheme.typography.titleLarge, color = Color.White)
                Spacer(Modifier.height(16.dp))
                // The pairing code field is on the page below.
                TextButton(
                    onClick = onClose,
                    colors = ButtonDefaults.textButtonColors(containerColor = Color.White, contentColor = Color.Black),
                    modifier = Modifier.heightIn(min = 48.dp),
                ) { Text("输入配对码", Modifier.padding(horizontal = 16.dp), fontWeight = FontWeight.SemiBold) }
            } else {
                ViewfinderCorners(Modifier.size(240.dp))
            }
            Spacer(Modifier.height(18.dp))
            val message = hint?.second
            Text(
                text = message ?: if (reason == null) "对准 Cloudy Server 上的二维码" else "",
                style = MaterialTheme.typography.bodyMedium,
                fontWeight = if (message != null) FontWeight.SemiBold else null,
                color = Color.White.copy(alpha = if (message != null) 1f else 0.85f),
                modifier = Modifier.padding(horizontal = 20.dp).semantics { liveRegion = LiveRegionMode.Polite },
            )
            Spacer(Modifier.weight(1f))
            Row(Modifier.fillMaxWidth().padding(horizontal = 20.dp), horizontalArrangement = Arrangement.SpaceBetween) {
                if (reason == null && camera?.cameraInfo?.hasFlashUnit() == true) {
                    ScannerButton(CloudyIcons.Torch, if (torch) "关闭手电筒" else "打开手电筒", "手电筒", active = torch) {
                        torch = !torch
                        camera?.cameraControl?.enableTorch(torch)
                    }
                } else {
                    Spacer(Modifier.size(48.dp))
                }
                ScannerButton(CloudyIcons.Picture, "从相册选择", "相册") {
                    picturePicker.launch(PickVisualMediaRequest(ActivityResultContracts.PickVisualMedia.ImageOnly))
                }
            }
        }
    }
}

@Composable
private fun ScannerButton(icon: ImageVector, description: String, caption: String, active: Boolean = false, onClick: () -> Unit) {
    Column(horizontalAlignment = Alignment.CenterHorizontally, verticalArrangement = Arrangement.spacedBy(4.dp)) {
        IconButton(
            onClick = onClick,
            modifier = Modifier.size(48.dp).background(if (active) Color.White else Color.White.copy(alpha = 0.16f), CircleShape),
        ) {
            Icon(icon, contentDescription = description, tint = if (active) Color.Black else Color.White, modifier = Modifier.size(24.dp))
        }
        // The button already says what it does; this is for the eyes.
        Text(caption, Modifier.clearAndSetSemantics {}, style = MaterialTheme.typography.labelMedium, color = Color.White)
    }
}

/** Four white brackets around the area to aim at. */
@Composable
private fun ViewfinderCorners(modifier: Modifier) {
    Canvas(modifier) {
        val stroke = 4.dp.toPx()
        val r = 24.dp.toPx()
        val len = 40.dp.toPx()
        for ((sx, sy) in listOf(1f to 1f, -1f to 1f, 1f to -1f, -1f to -1f)) {
            val x = if (sx > 0) 0f else size.width
            val y = if (sy > 0) 0f else size.height
            val path = Path().apply {
                moveTo(x, y + sy * len)
                lineTo(x, y + sy * r)
                quadraticTo(x, y, x + sx * r, y)
                lineTo(x + sx * len, y)
            }
            drawPath(path, Color.White, style = Stroke(stroke, cap = StrokeCap.Round))
        }
    }
}

/** What to do with each text the camera reads; the camera reads the same code many times a second. */
internal class PairingScanGate {
    enum class Verdict { ACCEPT, REJECT, IGNORE }

    private var accepted = false
    private var last: String? = null
    private var lastAt = 0L

    fun offer(text: String, nowMs: Long): Verdict {
        if (accepted) return Verdict.IGNORE
        if (isPairingInvite(text)) {
            accepted = true
            return Verdict.ACCEPT
        }
        if (text == last && nowMs - lastAt < REPEAT_MS) return Verdict.IGNORE
        last = text
        lastAt = nowMs
        return Verdict.REJECT
    }

    companion object {
        const val REPEAT_MS = 3000L
    }
}

internal fun cameraErrorText(code: Int): String = when (code) {
    CameraState.ERROR_CAMERA_IN_USE, CameraState.ERROR_MAX_CAMERAS_IN_USE -> "相机正被其他应用使用"
    CameraState.ERROR_CAMERA_DISABLED, CameraState.ERROR_DO_NOT_DISTURB_MODE_ENABLED -> "相机已被系统停用"
    else -> "无法打开相机"
}

private val QrOnly = mapOf(
    DecodeHintType.POSSIBLE_FORMATS to listOf(BarcodeFormat.QR_CODE),
    DecodeHintType.CHARACTER_SET to "UTF-8",
)

internal fun decodePairingFrame(
    reader: MultiFormatReader,
    plane: ByteBuffer,
    rowStride: Int,
    width: Int,
    height: Int,
): String? {
    // CameraX may omit the padding after the last visible row.
    if (width <= 0 || height <= 0 || rowStride < width ||
        (height - 1L) * rowStride + width > plane.remaining()
    ) return null
    val bytes = ByteArray(plane.remaining())
    plane.duplicate().get(bytes)
    val source = PlanarYUVLuminanceSource(bytes, rowStride, height, 0, 0, width, height, false)
    val bitmap = BinaryBitmap(HybridBinarizer(source))
    return runCatching { reader.decode(bitmap, QrOnly).text }.getOrNull()
}

private const val PICTURE_SIDE = 2000

private fun decodeQrPicture(context: Context, uri: Uri): String? = runCatching {
    val source = ImageDecoder.createSource(context.contentResolver, uri)
    val bitmap = ImageDecoder.decodeBitmap(source) { decoder, info, _ ->
        decoder.allocator = ImageDecoder.ALLOCATOR_SOFTWARE
        val longest = maxOf(info.size.width, info.size.height)
        if (longest > PICTURE_SIDE) {
            val scale = PICTURE_SIDE.toFloat() / longest
            decoder.setTargetSize((info.size.width * scale).toInt().coerceAtLeast(1), (info.size.height * scale).toInt().coerceAtLeast(1))
        }
    }
    val pixels = IntArray(bitmap.width * bitmap.height)
    bitmap.getPixels(pixels, 0, bitmap.width, 0, 0, bitmap.width, bitmap.height)
    decodeQrPixels(pixels, bitmap.width, bitmap.height)
}.getOrNull()

/** Tries both thresholds and light-on-dark codes; ZXing finds a QR code at any rotation by itself. */
internal fun decodeQrPixels(pixels: IntArray, width: Int, height: Int): String? {
    val source = RGBLuminanceSource(width, height, pixels)
    val hints = QrOnly + (DecodeHintType.TRY_HARDER to true)
    for (light in listOf(source, source.invert())) for (binarizer in listOf(HybridBinarizer(light), GlobalHistogramBinarizer(light))) {
        runCatching { MultiFormatReader().decode(BinaryBitmap(binarizer), hints).text }.getOrNull()?.let { return it }
    }
    return null
}
