package com.markio520.cloudymusic

import com.markio520.cloudymusic.ui.components.SceneLightness
import com.markio520.cloudymusic.ui.components.StackBlur
import java.util.Random
import kotlin.math.abs
import kotlin.math.roundToInt
import org.junit.Assert.*
import org.junit.Test

class PolishMainSceneTest {
    @Test
    fun blurMatchesTwoIndependentTriangularPassesIncludingAlpha() {
        val random = Random(417L)
        for ((w, h) in listOf(1 to 1, 1 to 13, 14 to 1, 19 to 11)) {
            val src = IntArray(w * h) { random.nextInt() }
            val copy = src.copyOf()
            for (radius in listOf(1, 2, 9, 25)) {
                val divisor = (radius + 1) * (radius + 1)
                fun pass(input: IntArray, across: Boolean): IntArray = IntArray(input.size) { i ->
                    var result = 0
                    for (shift in 0..24 step 8) {
                        var weighted = 0
                        for (d in -radius..radius) {
                            val x = (i % w + if (across) d else 0).coerceIn(0, w - 1)
                            val y = (i / w + if (across) 0 else d).coerceIn(0, h - 1)
                            weighted += ((input[y * w + x] ushr shift) and 255) * (radius + 1 - abs(d))
                        }
                        result = result or (((weighted + divisor / 2) / divisor) shl shift)
                    }
                    result
                }
                assertArrayEquals(pass(pass(src, true), false), StackBlur.blur(src, w, h, radius))
                assertArrayEquals(copy, src)
            }
        }
    }

    @Test
    fun sceneReadbackAndAllocationSamples() {
        val counter = runCatching {
            val bean = Class.forName("java.lang.management.ManagementFactory").getMethod("getThreadMXBean").invoke(null)
            val method = Class.forName("com.sun.management.ThreadMXBean").getMethod("getThreadAllocatedBytes", java.lang.Long.TYPE)
            val read = { method.invoke(bean, Thread.currentThread().id) as Long }
            check(read() >= 0)
            read
        }.getOrNull()
        for ((w, h) in listOf(45 to 100, 135 to 300, 300 to 135)) {
            val random = Random(812L)
            val src = IntArray(w * h) { random.nextInt() }
            val expected = FloatArray(48) { i ->
                val values = (w * (h * i / 48) until w * (h * (i + 1) / 48)).map {
                    SceneLightness.toSrgb(SceneLightness.luminance(src[it]))
                }.sorted()
                values[(values.lastIndex * 0.9f).roundToInt()]
            }
            var hash: Int? = null
            repeat(10) { round ->
                val allocated = counter?.invoke()
                val start = System.nanoTime()
                val near = StackBlur.blur(src, w, h, 4)
                val far = StackBlur.blur(src, w, h, 14)
                val shade = SceneLightness.of(src, w, h, w.toFloat() / h)
                val nanos = System.nanoTime() - start
                val bytes = if (allocated == null) -1L else counter.invoke() - allocated
                assertArrayEquals(expected, shade.rows, 0f)
                val result = near.contentHashCode() * 31 + far.contentHashCode()
                if (hash == null) hash = result
                assertEquals(hash, result)
                if (round >= 3) println("SCENE size=${w}x$h round=${round - 2} ns=$nanos bytes=$bytes hash=$result")
            }
        }
    }
}
