package com.markio520.cloudymusic.core

/**
 * Low-level JNI bridge into Go's shared core (`libcloudycore.so`).
 * All payloads and return values are UTF-8 JSON strings.
 */
object NativeBridge {
    @Volatile
    private var loaded = false

    @Volatile
    private var loadError: Throwable? = null

    fun ensureLoaded() {
        if (loaded) return
        synchronized(this) {
            if (loaded) return
            try {
                System.loadLibrary("cloudycore")
                loaded = true
            } catch (t: Throwable) {
                loadError = t
                throw IllegalStateException("无法加载 Cloudy Go 共享核心库 (libcloudycore.so): ${t.message}", t)
            }
        }
    }

    fun isAvailable(): Boolean {
        return try {
            ensureLoaded()
            true
        } catch (_: Throwable) {
            false
        }
    }

    fun invoke(method: String, payloadJson: String = "{}"): String {
        ensureLoaded()
        return nativeInvoke(method, payloadJson)
    }

    @JvmStatic
    private external fun nativeInvoke(method: String, payloadJson: String): String
}
