package com.markio520.cloudymusic.ui.screens

import com.google.zxing.BarcodeFormat
import com.google.zxing.MultiFormatReader
import com.google.zxing.qrcode.QRCodeWriter
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test
import java.nio.ByteBuffer

class QrScannerTest {
    @Test
    fun paddedCameraFrameDecodesWithoutReadingPastLastRow() {
        val width = 241
        val height = 241
        val stride = 256
        val text = "https://example.invalid/pair"
        val qr = QRCodeWriter().encode(text, BarcodeFormat.QR_CODE, width, height)
        val buffer = ByteBuffer.allocate(stride * (height - 1) + width)
        for (y in 0 until height) {
            for (x in 0 until width) {
                buffer.put(y * stride + x, if (qr[x, y]) 0.toByte() else 255.toByte())
            }
        }
        val reader = MultiFormatReader()
        assertEquals(text, decodePairingFrame(reader, buffer, stride, width, height))
        assertEquals(0, buffer.position())
        buffer.limit(buffer.limit() - 1)
        assertNull(decodePairingFrame(reader, buffer, stride, width, height))
    }
}
