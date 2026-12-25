package com.markio520.cloudymusic.data.update

import java.io.ByteArrayOutputStream
import java.io.FilterInputStream
import java.io.IOException
import java.io.InputStream
import java.net.HttpURLConnection
import java.net.URL
import java.util.Base64

/** Minimal HTTP GET used by the checker; faked in tests. */
fun interface UpdateHttp {
    /** Returns the status code and (for 200) the body, at most [maxBytes]; throws [IOException] on network failure. */
    @Throws(IOException::class)
    fun get(url: String, maxBytes: Int): HttpResponse
}

class HttpResponse(val code: Int, val body: ByteArray = ByteArray(0))

/** HttpURLConnection client: HTTPS only, follows GitHub's redirect to the asset host, short timeouts. */
class UrlConnectionUpdateHttp(private val userAgent: String) : UpdateHttp {
    override fun get(url: String, maxBytes: Int): HttpResponse {
        val conn = connect(url)
        try {
            if (conn.responseCode != HttpURLConnection.HTTP_OK) return HttpResponse(conn.responseCode)
            val out = ByteArrayOutputStream()
            conn.inputStream.use { input ->
                val buf = ByteArray(8 * 1024)
                while (true) {
                    val n = input.read(buf)
                    if (n < 0) break
                    out.write(buf, 0, n)
                    if (out.size() > maxBytes) throw IOException("response too large")
                }
            }
            return HttpResponse(conn.responseCode, out.toByteArray())
        } finally {
            conn.disconnect()
        }
    }

    /** The body as a stream, for the package itself; closing it ends the connection. */
    fun open(url: String): InputStream {
        val conn = connect(url)
        try {
            if (conn.responseCode != HttpURLConnection.HTTP_OK) throw IOException("HTTP ${conn.responseCode}")
            val body = conn.inputStream
            return object : FilterInputStream(body) {
                override fun close() {
                    runCatching { super.close() }
                    conn.disconnect()
                }
            }
        } catch (e: IOException) {
            conn.disconnect()
            throw e
        }
    }

    /** An answered connection that is not a redirect. */
    private fun connect(url: String): HttpURLConnection {
        var target = URL(url)
        repeat(5) {
            if (target.protocol != "https") throw IOException("refusing non-HTTPS url")
            val conn = target.openConnection() as HttpURLConnection
            try {
                conn.instanceFollowRedirects = false
                conn.connectTimeout = 10_000
                conn.readTimeout = 15_000
                conn.setRequestProperty("User-Agent", userAgent)
                conn.setRequestProperty("Accept", "application/octet-stream, application/json")
                if (conn.responseCode !in 300..399) return conn
                val location = conn.getHeaderField("Location") ?: throw IOException("redirect without location")
                target = URL(target, location)
            } catch (e: IOException) {
                conn.disconnect()
                throw e
            }
            conn.disconnect()
        }
        throw IOException("too many redirects")
    }
}

/** What the installed app looks like, for comparing against a manifest. */
data class InstalledApp(
    val applicationId: String,
    val versionCode: Int,
    val sdkInt: Int,
    val supportedAbis: List<String>,
)

sealed interface UpdateCheckResult {
    /** 404 (nothing published yet), not newer, or not for this device. */
    data object UpToDate : UpdateCheckResult

    /** Network failure, bad manifest or bad signature. */
    data class Failed(val reason: String, val step: FailedStep = FailedStep.MANIFEST) : UpdateCheckResult

    enum class FailedStep(val label: String) {
        NETWORK("连不上更新服务，点按重试"),
        SIGNATURE("更新签名不对，已停止"),
        MANIFEST("更新信息有误，点按重试"),
    }

    /** Consent not given yet: nothing was fetched. */
    data object NotAllowed : UpdateCheckResult

    /**
     * A newer compatible version. [verified] is true only when the manifest bytes carried a valid Ed25519
     * signature from the configured release key; only then may it ever be installed in-app.
     */
    data class Available(
        val manifest: UpdateManifest,
        val verified: Boolean,
        val delta: UpdateDelta?,
    ) : UpdateCheckResult
}

/**
 * One-shot check run when the user taps 检查更新 (never in the background, never before consent):
 * manifest → signature (when a public key is configured) → applicationId / version / device checks →
 * delta matching against the installed base APK.
 */
class UpdateChecker(
    private val http: UpdateHttp,
    /** Base64 of the raw 32-byte Ed25519 key; blank while no release key exists. */
    private val publicKeyBase64: String,
    private val installed: InstalledApp,
    private val consentGranted: () -> Boolean,
    /** SHA-256 of the installed base APK. The app installs whole packages only and leaves this out. */
    private val installedApkSha256: () -> String? = { null },
    private val manifestUrl: String = UpdateEndpoints.MANIFEST_URL,
    private val signatureUrl: String = UpdateEndpoints.SIGNATURE_URL,
) {
    val hasPublicKey: Boolean get() = decodeKey(publicKeyBase64) != null

    fun check(): UpdateCheckResult {
        if (!consentGranted()) return UpdateCheckResult.NotAllowed
        val manifestResponse = try {
            http.get(manifestUrl, MAX_MANIFEST_BYTES)
        } catch (e: IOException) {
            return UpdateCheckResult.Failed("网络错误", UpdateCheckResult.FailedStep.NETWORK)
        }
        if (manifestResponse.code == HttpURLConnection.HTTP_NOT_FOUND) return UpdateCheckResult.UpToDate
        if (manifestResponse.code != HttpURLConnection.HTTP_OK) return UpdateCheckResult.Failed("HTTP ${manifestResponse.code}", UpdateCheckResult.FailedStep.NETWORK)
        val bytes = manifestResponse.body

        val key = decodeKey(publicKeyBase64)
        val verified = if (key != null) {
            val sigResponse = try {
                http.get(signatureUrl, MAX_SIGNATURE_BYTES)
            } catch (e: IOException) {
                return UpdateCheckResult.Failed("网络错误", UpdateCheckResult.FailedStep.NETWORK)
            }
            if (sigResponse.code != HttpURLConnection.HTTP_OK) return UpdateCheckResult.Failed("缺少签名", UpdateCheckResult.FailedStep.SIGNATURE)
            val signature = decodeSignature(sigResponse.body) ?: return UpdateCheckResult.Failed("签名格式错误", UpdateCheckResult.FailedStep.SIGNATURE)
            if (!Ed25519.verify(key, bytes, signature)) return UpdateCheckResult.Failed("签名无效", UpdateCheckResult.FailedStep.SIGNATURE)
            true
        } else {
            false
        }

        val manifest = try {
            UpdateManifestParser.parse(bytes)
        } catch (e: UpdateManifestException) {
            return UpdateCheckResult.Failed(e.message ?: "清单无效")
        }
        if (manifest.applicationId != installed.applicationId) return UpdateCheckResult.Failed("清单不属于本应用")
        if (!UpdateRules.isNewer(manifest, installed.versionCode)) return UpdateCheckResult.UpToDate
        if (!UpdateRules.isCompatible(manifest, installed.sdkInt, installed.supportedAbis)) return UpdateCheckResult.UpToDate
        val delta = if (manifest.deltas.any { it.fromVersionCode == installed.versionCode }) {
            UpdateRules.matchingDelta(manifest, installed.versionCode, installedApkSha256())
        } else {
            null
        }
        return UpdateCheckResult.Available(manifest, verified, delta)
    }

    companion object {
        const val MAX_MANIFEST_BYTES = 256 * 1024
        const val MAX_SIGNATURE_BYTES = 1024

        fun decodeKey(base64: String): ByteArray? = runCatching { Base64.getDecoder().decode(base64.trim()) }
            .getOrNull()?.takeIf { base64.isNotBlank() && it.size == 32 }

        /** `.sig` = base64 of the 64 raw signature bytes (surrounding whitespace ignored). */
        fun decodeSignature(body: ByteArray): ByteArray? = runCatching {
            Base64.getDecoder().decode(String(body, Charsets.US_ASCII).trim())
        }.getOrNull()?.takeIf { it.size == 64 }
    }
}
