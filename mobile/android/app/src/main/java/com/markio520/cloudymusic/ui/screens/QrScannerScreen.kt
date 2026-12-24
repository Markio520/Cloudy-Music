package com.markio520.cloudymusic.ui.screens

import com.markio520.cloudymusic.ui.components.CloudyIcons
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
import androidx.compose.foundation.border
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
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.rounded.Close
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
import com.google.zxing.common.HybridBinarizer
import com.google.zxing.MultiFormatReader
import com.google.zxing.PlanarYUVLuminanceSource
import java.nio.ByteBuffer
import java.util.concurrent.atomic.AtomicBoolean
import java.util.concurrent.Executors

/**
 * Offline CameraX + ZXing QR Code scanner for Private Cloud pairing links.
 * Requires zero Google Play Services dependencies.
 */
@Composable
fun QrScannerScreen(
    onScanned: (String) -> Unit,
    onClose: () -> Unit,
) {
    val context = LocalContext.current
    val lifecycleOwner = LocalLifecycleOwner.current
    val previewView = remember(context) { PreviewView(context) }
    val scanned = rememberUpdatedState(onScanned)
    var cameraError by remember { mutableStateOf<String?>(null) }

    DisposableEffect(previewView, lifecycleOwner) {
        val executor = Executors.newSingleThreadExecutor()
        val main = ContextCompat.getMainExecutor(context)
        val providerFuture = ProcessCameraProvider.getInstance(context)
        var cameraProvider: ProcessCameraProvider? = null
        var analyzer: ImageAnalysis? = null
        var disposed = false
        val delivered = AtomicBoolean(false)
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
                    if (delivered.get()) return@setAnalyzer
                    val plane = image.planes[0]
                    val text = decodePairingFrame(reader, plane.buffer, plane.rowStride, image.width, image.height)
                    if (!text.isNullOrBlank() && delivered.compareAndSet(false, true)) {
                        main.execute { if (!disposed) scanned.value(text) }
                    }
                } finally {
                    image.close()
                }
            }
            runCatching {
                provider.unbindAll()
                val camera = provider.bindToLifecycle(lifecycleOwner, CameraSelector.DEFAULT_BACK_CAMERA, preview, analysis)
                // A camera that is taken or blocked by policy fails after binding.
                camera.cameraInfo.cameraState.observe(lifecycleOwner) { state ->
                    if (!disposed) cameraError = state.error?.let { cameraErrorText(it.code) }
                }
            }.onFailure { cameraError = "没有可用的后置相机" }
        }, main)
        onDispose {
            disposed = true
            delivered.set(true)
            analyzer?.clearAnalyzer()
            cameraProvider?.unbindAll()
            executor.shutdown()
        }
    }

    Box(
        modifier = Modifier
            .fillMaxSize()
            .background(Color.Black),
    ) {
        AndroidView(factory = { previewView }, modifier = Modifier.fillMaxSize())

        // Minimalist Viewfinder Overlay
        Column(
            modifier = Modifier
                .fillMaxSize()
                .statusBarsPadding()
                .navigationBarsPadding()
                .padding(20.dp),
            horizontalAlignment = Alignment.CenterHorizontally,
        ) {
            Row(
                modifier = Modifier.fillMaxWidth(),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                IconButton(onClick = onClose) {
                    Icon(CloudyIcons.Close, contentDescription = "关闭扫码", tint = Color.White, modifier = Modifier.size(28.dp))
                }
                Text("扫描私人云二维码", style = MaterialTheme.typography.titleLarge, color = Color.White)
            }
            Spacer(Modifier.weight(1f))
            cameraError?.let { reason ->
                Text(reason, style = MaterialTheme.typography.titleMedium, color = Color.White)
                Spacer(Modifier.height(12.dp))
                // The pairing code field is on the page below.
                TextButton(onClick = onClose) { Text("输入配对码") }
                Spacer(Modifier.weight(1f))
                return@Column
            }
            Box(
                modifier = Modifier
                    .size(240.dp)
                    .border(2.dp, Color(0xFF4DA3FF), RoundedCornerShape(24.dp)),
            )
            Spacer(Modifier.height(18.dp))
            Text(
                text = "扫描配对二维码",
                style = MaterialTheme.typography.bodyMedium,
                color = Color.White.copy(alpha = 0.85f),
            )
            Spacer(Modifier.weight(1f))
        }
    }
}

internal fun cameraErrorText(code: Int): String = when (code) {
    CameraState.ERROR_CAMERA_IN_USE, CameraState.ERROR_MAX_CAMERAS_IN_USE -> "相机正被其他应用使用"
    CameraState.ERROR_CAMERA_DISABLED, CameraState.ERROR_DO_NOT_DISTURB_MODE_ENABLED -> "相机已被系统停用"
    else -> "无法打开相机"
}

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
    return runCatching { reader.decode(bitmap).text }.getOrNull()
}
