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

    private val invite = "https://cloud.example.invalid#AB12CD"

    @Test
    fun onlyAPairingLinkEndsTheScan() {
        val gate = PairingScanGate()
        assertEquals(PairingScanGate.Verdict.REJECT, gate.offer("https://example.invalid/menu", 0))
        assertEquals("同一个码 3 秒内不重复提示", PairingScanGate.Verdict.IGNORE, gate.offer("https://example.invalid/menu", 2_900))
        assertEquals(PairingScanGate.Verdict.REJECT, gate.offer("另一个码", 2_950))
        assertEquals(PairingScanGate.Verdict.REJECT, gate.offer("另一个码", 6_000))
        assertEquals(PairingScanGate.Verdict.ACCEPT, gate.offer(invite, 6_100))
        assertEquals("只交出一次", PairingScanGate.Verdict.IGNORE, gate.offer(invite, 6_200))
    }

    @Test
    fun pictureDecodesTurnedAndLightOnDark() {
        val side = 300
        val qr = QRCodeWriter().encode(invite, BarcodeFormat.QR_CODE, side, side)
        fun pixels(dark: Int, light: Int, at: (Int, Int) -> Boolean) =
            IntArray(side * side) { if (at(it % side, it / side)) dark else light }
        val black = 0xFF000000.toInt()
        val white = 0xFFFFFFFF.toInt()
        assertEquals(invite, decodeQrPixels(pixels(black, white) { x, y -> qr[x, y] }, side, side))
        assertEquals(invite, decodeQrPixels(pixels(black, white) { x, y -> qr[y, side - 1 - x] }, side, side))
        assertEquals(invite, decodeQrPixels(pixels(white, black) { x, y -> qr[x, y] }, side, side))
        assertNull(decodeQrPixels(IntArray(side * side) { white }, side, side))
    }
}
