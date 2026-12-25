package com.markio520.cloudymusic.core

/** What carries calls to the Go core. Payloads and replies are UTF-8 JSON. */
interface CoreTransport {
    fun invoke(callId: Long, method: String, payload: ByteArray): ByteArray

    /** Ends the call [callId] early, from any thread, before or while it runs. */
    fun cancel(callId: Long)
}

/** JNI bridge into Go's shared core (`libcloudycore.so`). */
object NativeBridge : CoreTransport {
    @Volatile
    private var loaded = false

    private fun ensureLoaded() {
        if (loaded) return
        synchronized(this) {
            if (loaded) return
            try {
                System.loadLibrary("cloudycore")
                loaded = true
            } catch (t: LinkageError) {
                throw IllegalStateException("核心组件没有装好，请重新安装 Cloudy", t)
            }
        }
    }

    override fun invoke(callId: Long, method: String, payload: ByteArray): ByteArray {
        ensureLoaded()
        return nativeInvoke(callId, method.toByteArray(), payload)
    }

    override fun cancel(callId: Long) {
        if (loaded) nativeCancel(callId)
    }

    // Byte arrays, not strings: JNI's own strings are a modified UTF-8 that
    // spells emoji and NUL differently from the Go side.
    @JvmStatic
    private external fun nativeInvoke(callId: Long, method: ByteArray, payload: ByteArray): ByteArray

    @JvmStatic
    private external fun nativeCancel(callId: Long)
}
